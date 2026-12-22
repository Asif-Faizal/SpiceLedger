package graphql

import (
	"context"
	"fmt"

	marketpb "github.com/Asif-Faizal/SpiceLedger-Backend/market/pb"
	"github.com/shopspring/decimal"
)

func (r *queryResolver) SellableLots(ctx context.Context, spiceGradeID string) ([]*SellableLot, error) {
	resp, err := r.server.marketClient.GetSellableLots(ctx, &marketpb.GetSellableLotsRequest{SpiceGradeId: spiceGradeID})
	if err != nil {
		return nil, err
	}
	var p decimalParser
	out := make([]*SellableLot, len(resp.Lots))
	for i, lot := range resp.Lots {
		out[i] = &SellableLot{
			BuyLotID:      lot.BuyLotId,
			PurchaseDate:  lot.PurchaseDate,
			PurchasePrice: p.required(lot.PurchasePrice),
			RemainingQty:  p.required(lot.RemainingQty),
			ReservedQty:   p.required(lot.ReservedQty),
			AvailableQty:  p.required(lot.AvailableQty),
		}
	}
	return out, p.err
}

func (r *queryResolver) MarketplaceListings(ctx context.Context, scope *ListingScope, productID *string, skip *int, take *int) ([]*Listing, error) {
	req := &marketpb.ListListingsRequest{}
	if scope != nil {
		req.Scope = scope.String()
	}
	if productID != nil {
		req.ProductId = *productID
	}
	if skip != nil && *skip > 0 {
		req.Skip = uint32(*skip)
	}
	if take != nil && *take > 0 {
		req.Take = uint32(*take)
	}
	resp, err := r.server.marketClient.ListListings(ctx, req)
	if err != nil {
		return nil, err
	}
	out := make([]*Listing, len(resp.Listings))
	for i, l := range resp.Listings {
		if out[i], err = listingFromPB(l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *queryResolver) MarketplaceListing(ctx context.Context, id string) (*Listing, error) {
	return listingResult(r.server.marketClient.GetListing(ctx, &marketpb.ListingIdRequest{ListingId: id}))
}

func (r *mutationResolver) CreateListing(ctx context.Context, input CreateListingInput) (*Listing, error) {
	req := &marketpb.CreateListingRequest{
		SpiceGradeId:   input.SpiceGradeID,
		IdempotencyKey: idempotencyKeyFrom(ctx, input.IdempotencyKey),
	}
	for _, lot := range input.Lots {
		req.Lots = append(req.Lots, &marketpb.ListingLotInput{BuyLotId: lot.BuyLotID, Quantity: lot.Quantity.String()})
	}
	if input.MinPrice != nil {
		req.MinPrice = input.MinPrice.String()
	}
	if input.ExpiresAt != nil {
		req.ExpiresAt = *input.ExpiresAt
	}
	return listingResult(r.server.marketClient.CreateListing(ctx, req))
}

func (r *mutationResolver) PlaceBid(ctx context.Context, listingID string, price decimal.Decimal) (*Listing, error) {
	return listingResult(r.server.marketClient.PlaceBid(ctx, &marketpb.PlaceBidRequest{ListingId: listingID, Price: price.String()}))
}

func (r *mutationResolver) CloseListing(ctx context.Context, listingID string) (*Listing, error) {
	return listingResult(r.server.marketClient.CloseListing(ctx, &marketpb.ListingIdRequest{ListingId: listingID}))
}

func (r *mutationResolver) CancelListing(ctx context.Context, listingID string) (*Listing, error) {
	return listingResult(r.server.marketClient.CancelListing(ctx, &marketpb.ListingIdRequest{ListingId: listingID}))
}

func listingResult(resp *marketpb.ListingResponse, err error) (*Listing, error) {
	if err != nil {
		return nil, err
	}
	return listingFromPB(resp.GetListing())
}

func listingFromPB(l *marketpb.Listing) (*Listing, error) {
	if l == nil {
		return nil, fmt.Errorf("missing listing")
	}
	var p decimalParser
	out := &Listing{
		ID:              l.Id,
		SpiceGradeID:    l.SpiceGradeId,
		ProductID:       l.ProductId,
		ProductName:     l.ProductName,
		GradeName:       l.GradeName,
		SellerName:      l.SellerName,
		SellerCity:      l.SellerCity,
		Quantity:        p.required(l.Quantity),
		MinPrice:        p.optional(l.MinPrice),
		Status:          l.Status,
		Ended:           l.Ended,
		ExpiresAt:       optionalString(l.ExpiresAt),
		CreatedAt:       l.CreatedAt,
		ClosedAt:        optionalString(l.ClosedAt),
		BidCount:        int(l.BidCount),
		HighestBid:      p.optional(l.HighestBid),
		IsMine:          l.IsMine,
		IsHighestBidder: l.IsHighestBidder,
		MyBestBid:       p.optional(l.MyBestBid),
		BuyerName:       optionalString(l.BuyerName),
		Lots:            make([]*ListingLot, len(l.Lots)),
		Bids:            make([]*Bid, len(l.Bids)),
	}
	for i, lot := range l.Lots {
		out.Lots[i] = &ListingLot{PurchaseDate: lot.PurchaseDate, Quantity: p.required(lot.Quantity)}
	}
	for i, bid := range l.Bids {
		out.Bids[i] = &Bid{
			ID:         bid.Id,
			Price:      p.required(bid.Price),
			CreatedAt:  bid.CreatedAt,
			IsMine:     bid.IsMine,
			BidderName: optionalString(bid.BidderName),
		}
	}
	return out, p.err
}

// decimalParser keeps the first error so a struct can be filled in one expression.
type decimalParser struct{ err error }

func (p *decimalParser) required(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(raw)
	if err != nil && p.err == nil {
		p.err = fmt.Errorf("invalid decimal %q", raw)
	}
	return d
}

func (p *decimalParser) optional(raw string) *decimal.Decimal {
	if raw == "" {
		return nil
	}
	d := p.required(raw)
	return &d
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
