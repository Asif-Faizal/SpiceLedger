package market

import (
	"context"
	"strings"
	"time"

	pb "github.com/Asif-Faizal/SpiceLedger-Backend/market/pb"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// marketplaceActor is the signed-in account. Unlike trades, marketplace calls
// never accept a user id from the request.
func marketplaceActor(ctx context.Context) (string, error) {
	accountID, _ := ctx.Value(util.AccountIDKey).(string)
	if accountID == "" {
		return "", status.Error(codes.Unauthenticated, "unauthenticated: sign in to use the marketplace")
	}
	return accountID, nil
}

func parseDecimal(field, raw string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil {
		return decimal.Decimal{}, invalidf("%s must be a number", field)
	}
	return d, nil
}

func (server *GrpcServer) GetSellableLots(ctx context.Context, req *pb.GetSellableLotsRequest) (*pb.GetSellableLotsResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	lots, err := server.marketService.GetSellableLots(ctx, actor, req.GetSpiceGradeId())
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*pb.SellableLot, len(lots))
	for i, lot := range lots {
		out[i] = &pb.SellableLot{
			BuyLotId:      lot.ID,
			PurchaseDate:  formatDay(lot.TradeDate),
			PurchasePrice: lot.Price.String(),
			RemainingQty:  lot.RemainingQty.String(),
			ReservedQty:   lot.ReservedQty.String(),
			AvailableQty:  lot.AvailableQty().String(),
		}
	}
	return &pb.GetSellableLotsResponse{Lots: out}, nil
}

func (server *GrpcServer) CreateListing(ctx context.Context, req *pb.CreateListingRequest) (*pb.ListingResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	in := CreateListingRequest{
		SellerID:       actor,
		SpiceGradeID:   req.GetSpiceGradeId(),
		IdempotencyKey: IdempotencyKeyFromContext(ctx, req.GetIdempotencyKey()),
	}
	for _, lot := range req.GetLots() {
		qty, err := parseDecimal("quantity", lot.GetQuantity())
		if err != nil {
			return nil, toStatus(err)
		}
		in.Lots = append(in.Lots, ListingLotRequest{BuyLotID: lot.GetBuyLotId(), Quantity: qty})
	}
	if raw := strings.TrimSpace(req.GetMinPrice()); raw != "" {
		price, err := parseDecimal("minimum price", raw)
		if err != nil {
			return nil, toStatus(err)
		}
		in.MinPrice = &price
	}
	if raw := strings.TrimSpace(req.GetExpiresAt()); raw != "" {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, toStatus(invalidf("expires_at must be an RFC 3339 time with a time zone"))
		}
		in.ExpiresAt = &at
	}
	view, err := server.marketService.CreateListing(ctx, in)
	return listingResponse(view, actor, err)
}

func (server *GrpcServer) PlaceBid(ctx context.Context, req *pb.PlaceBidRequest) (*pb.ListingResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	price, err := parseDecimal("price", req.GetPrice())
	if err != nil {
		return nil, toStatus(err)
	}
	view, err := server.marketService.PlaceBid(ctx, actor, req.GetListingId(), price)
	return listingResponse(view, actor, err)
}

func (server *GrpcServer) CloseListing(ctx context.Context, req *pb.ListingIdRequest) (*pb.ListingResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	view, err := server.marketService.CloseListing(ctx, actor, req.GetListingId())
	return listingResponse(view, actor, err)
}

func (server *GrpcServer) CancelListing(ctx context.Context, req *pb.ListingIdRequest) (*pb.ListingResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	view, err := server.marketService.CancelListing(ctx, actor, req.GetListingId())
	return listingResponse(view, actor, err)
}

func (server *GrpcServer) GetListing(ctx context.Context, req *pb.ListingIdRequest) (*pb.ListingResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	view, err := server.marketService.GetListing(ctx, actor, req.GetListingId())
	return listingResponse(view, actor, err)
}

func (server *GrpcServer) ListListings(ctx context.Context, req *pb.ListListingsRequest) (*pb.ListListingsResponse, error) {
	actor, err := marketplaceActor(ctx)
	if err != nil {
		return nil, err
	}
	views, err := server.marketService.ListListings(ctx, actor, ListingFilter{
		Scope:     strings.ToUpper(strings.TrimSpace(req.GetScope())),
		ProductID: req.GetProductId(),
		Skip:      uint(req.GetSkip()),
		Take:      uint(req.GetTake()),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*pb.Listing, len(views))
	for i, view := range views {
		out[i] = toProtoListing(view, actor)
	}
	return &pb.ListListingsResponse{Listings: out}, nil
}

func listingResponse(view *ListingView, viewerID string, err error) (*pb.ListingResponse, error) {
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.ListingResponse{Listing: toProtoListing(view, viewerID)}, nil
}

// toProtoListing decides what each viewer sees. Everyone sees bid amounts. Only
// the seller sees who bid, and nobody is sent the seller's purchase price.
func toProtoListing(v *ListingView, viewerID string) *pb.Listing {
	isMine := v.SellerID == viewerID
	out := &pb.Listing{
		Id:              v.ID,
		SpiceGradeId:    v.SpiceGradeID,
		ProductId:       v.ProductID,
		ProductName:     v.ProductName,
		GradeName:       v.GradeName,
		SellerName:      v.SellerName,
		SellerCity:      v.SellerCity,
		Quantity:        v.Quantity.String(),
		MinPrice:        nullDecimal(v.MinPrice),
		Status:          v.Status,
		Ended:           v.Ended,
		ExpiresAt:       formatInstant(v.ExpiresAt),
		CreatedAt:       formatInstant(&v.CreatedAt),
		ClosedAt:        formatInstant(v.ClosedAt),
		BidCount:        uint32(v.BidCount),
		HighestBid:      nullDecimal(v.HighestBidPrice),
		IsMine:          isMine,
		IsHighestBidder: v.HighestBidderID == viewerID,
		MyBestBid:       nullDecimal(v.ViewerBestPrice),
	}
	if isMine {
		out.BuyerName = v.HighestBidder
	}
	for _, lot := range v.Lots {
		out.Lots = append(out.Lots, &pb.ListingLot{
			PurchaseDate: formatDay(lot.PurchaseDate),
			Quantity:     lot.Quantity.String(),
		})
	}
	for _, bid := range v.Bids {
		row := &pb.Bid{
			Id:        bid.ID,
			Price:     bid.Price.String(),
			CreatedAt: formatInstant(&bid.CreatedAt),
			IsMine:    bid.BidderID == viewerID,
		}
		if isMine {
			row.BidderName = bid.BidderName
		}
		out.Bids = append(out.Bids, row)
	}
	return out
}

func nullDecimal(d decimal.NullDecimal) string {
	if !d.Valid {
		return ""
	}
	return d.Decimal.String()
}

func formatInstant(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
