package market

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"

	"github.com/Asif-Faizal/SpiceLedger-Backend/market/money"
	"github.com/segmentio/ksuid"
	"github.com/shopspring/decimal"
)

const (
	ListingOpen      = "open"
	ListingSold      = "sold"
	ListingCancelled = "cancelled"
	ListingExpired   = "expired"

	ListingScopeOpen = "OPEN" // open listings from other merchants
	ListingScopeMine = "MINE" // everything the viewer listed
	ListingScopeBids = "BIDS" // everything the viewer has bid on

	maxListingLots     = 50
	maxListingDuration = 90 * 24 * time.Hour
	maxListingPage     = 50

	// ExpirySweepInterval is how often due listings are closed.
	ExpirySweepInterval = 15 * time.Second
	expirySweepBatch    = 100
)

var (
	ErrListingNotFound = errString("listing not found")
	ErrListingClosed   = errString("this listing is already closed")
	ErrListingEnded    = errString("bidding on this listing has ended")
	ErrNotListingOwner = errString("only the merchant who created this listing can do that")
	ErrOwnListing      = errString("you cannot bid on your own listing")
	ErrNoBids          = errString("there are no bids to accept yet")
	ErrMerchantOnly    = errString("only merchants can use the marketplace")
	ErrLotUnavailable  = errString("one of the selected purchases does not have enough free stock")
)

// ListingLotRequest offers part or all of one purchase lot.
type ListingLotRequest struct {
	BuyLotID string
	Quantity decimal.Decimal
}

type CreateListingRequest struct {
	SellerID       string
	SpiceGradeID   string
	Lots           []ListingLotRequest
	MinPrice       *decimal.Decimal // per kg, optional
	ExpiresAt      *time.Time       // optional; nil stays open until the seller closes it
	IdempotencyKey string
}

// Listing is one grade offered as a whole to a single winner. Prices are per kg.
type Listing struct {
	ID              string
	SellerID        string
	SpiceGradeID    string
	Quantity        decimal.Decimal
	MinPrice        decimal.NullDecimal
	Status          string
	ExpiresAt       *time.Time
	HighestBidPrice decimal.NullDecimal
	HighestBidderID string
	BidCount        int
	CreatedAt       time.Time
	ClosedAt        *time.Time

	// Ended is true once expires_at has passed, on the database clock.
	Ended bool
}

type ListingLot struct {
	ListingID    string
	BuyLotID     string
	Quantity     decimal.Decimal
	PurchaseDate time.Time
}

type Bid struct {
	ID         string
	ListingID  string
	BidderID   string
	BidderName string
	Price      decimal.Decimal
	CreatedAt  time.Time
}

// ListingView is a listing with display names and the viewer's own bid.
type ListingView struct {
	Listing
	ProductID       string
	ProductName     string
	GradeName       string
	SellerName      string
	SellerCity      string
	HighestBidder   string
	ViewerBestPrice decimal.NullDecimal
	Lots            []*ListingLot
	Bids            []*Bid // only on a single listing
}

type ListingFilter struct {
	Scope     string
	ProductID string
	Skip      uint
	Take      uint
}

type MarketplaceService interface {
	// GetSellableLots returns the merchant's open lots of a grade, oldest first.
	GetSellableLots(ctx context.Context, userID, gradeID string) ([]*BuyLot, error)
	CreateListing(ctx context.Context, req CreateListingRequest) (*ListingView, error)
	PlaceBid(ctx context.Context, bidderID, listingID string, price decimal.Decimal) (*ListingView, error)
	// CloseListing sells the listing to the highest bidder.
	CloseListing(ctx context.Context, sellerID, listingID string) (*ListingView, error)
	// CancelListing withdraws an open listing and frees its stock.
	CancelListing(ctx context.Context, sellerID, listingID string) (*ListingView, error)
	GetListing(ctx context.Context, viewerID, listingID string) (*ListingView, error)
	ListListings(ctx context.Context, viewerID string, filter ListingFilter) ([]*ListingView, error)
	// SettleDueListings closes every listing whose time has passed. It is safe
	// to run on several servers at once: each listing row is locked and rechecked.
	SettleDueListings(ctx context.Context) (int, error)
}

func (s *MarketService) GetSellableLots(ctx context.Context, userID, gradeID string) ([]*BuyLot, error) {
	if gradeID == "" {
		return nil, invalidf("spice_grade_id is required")
	}
	if err := s.repository.EnsureMerchant(ctx, userID); err != nil {
		return nil, err
	}
	return s.repository.ReadOpenBuyLots(ctx, userID, gradeID)
}

func normalizeListing(req *CreateListingRequest) error {
	if req.SpiceGradeID == "" {
		return invalidf("spice_grade_id is required")
	}
	if len(req.Lots) == 0 {
		return invalidf("select at least one purchase to list")
	}
	if len(req.Lots) > maxListingLots {
		return invalidf("a listing can hold at most %d purchases", maxListingLots)
	}
	seen := make(map[string]bool, len(req.Lots))
	for i := range req.Lots {
		lot := &req.Lots[i]
		if lot.BuyLotID == "" {
			return invalidf("buy_lot_id is required")
		}
		if seen[lot.BuyLotID] {
			return invalidf("the same purchase is selected twice")
		}
		seen[lot.BuyLotID] = true
		qty, err := money.NormalizeQuantity(lot.Quantity)
		if err != nil {
			return invalidf("%s", err.Error())
		}
		lot.Quantity = qty
	}
	if req.MinPrice != nil {
		price, err := money.NormalizePrice(*req.MinPrice)
		if err != nil {
			return invalidf("minimum %s", err.Error())
		}
		req.MinPrice = &price
	}
	if req.ExpiresAt != nil {
		at := req.ExpiresAt.UTC().Truncate(time.Second)
		now := time.Now().UTC()
		if !at.After(now) {
			return invalidf("expiry time must be in the future")
		}
		if at.After(now.Add(maxListingDuration)) {
			return invalidf("expiry time must be within 90 days")
		}
		req.ExpiresAt = &at
	}
	return validateIdempotencyKey(req.IdempotencyKey)
}

func (s *MarketService) CreateListing(ctx context.Context, req CreateListingRequest) (*ListingView, error) {
	if err := normalizeListing(&req); err != nil {
		return nil, err
	}
	id, err := withRetry(ctx, s, "CREATE_LISTING", func() (*string, error) {
		return s.createListingOnce(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetListing(ctx, req.SellerID, *id)
}

func (s *MarketService) createListingOnce(ctx context.Context, req CreateListingRequest) (*string, error) {
	session, err := s.beginMarketplace(ctx, req.SellerID)
	defer session.close()
	if err != nil {
		return nil, err
	}
	if err = s.repository.EnsureGrade(session.txCtx, req.SpiceGradeID, true); err != nil {
		return nil, err
	}
	lots, err := s.lockInventory(session.txCtx, req.SellerID, req.SpiceGradeID)
	if err != nil {
		return nil, err
	}
	// The position lock serializes retries of the same request, so a retry sees
	// the listing the first attempt created.
	if req.IdempotencyKey != "" {
		existing, err := s.repository.FindListingByKey(session.txCtx, req.SellerID, req.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if existing != "" {
			return &existing, nil
		}
	}

	byID := lotsByID(lots)
	total := decimal.Zero
	for _, want := range req.Lots {
		lot := byID[want.BuyLotID]
		if lot == nil || lot.AvailableQty().LessThan(want.Quantity) {
			return nil, ErrLotUnavailable
		}
		total = total.Add(want.Quantity)
	}
	if _, err := money.NormalizeQuantity(total); err != nil {
		return nil, invalidf("%s", err.Error())
	}

	listing := &Listing{
		ID:           ksuid.New().String(),
		SellerID:     req.SellerID,
		SpiceGradeID: req.SpiceGradeID,
		Quantity:     total,
		ExpiresAt:    req.ExpiresAt,
	}
	if req.MinPrice != nil {
		listing.MinPrice = decimal.NewNullDecimal(*req.MinPrice)
	}
	if err = s.repository.InsertListing(session.txCtx, listing, req.IdempotencyKey); err != nil {
		if isDuplicateKey(err) {
			return nil, ErrIdempotencyConflict
		}
		return nil, err
	}
	for _, want := range req.Lots {
		if err = s.repository.ReserveLotQty(session.txCtx, want.BuyLotID, want.Quantity); err != nil {
			return nil, err
		}
		if err = s.repository.InsertListingLot(session.txCtx, &ListingLot{
			ListingID:    listing.ID,
			BuyLotID:     want.BuyLotID,
			Quantity:     want.Quantity,
			PurchaseDate: byID[want.BuyLotID].TradeDate,
		}); err != nil {
			return nil, err
		}
	}
	if err = session.commit(); err != nil {
		return nil, err
	}
	return &listing.ID, nil
}

func (s *MarketService) PlaceBid(ctx context.Context, bidderID, listingID string, price decimal.Decimal) (*ListingView, error) {
	price, err := money.NormalizePrice(price)
	if err != nil {
		return nil, invalidf("%s", err.Error())
	}
	_, err = withRetry(ctx, s, "BID", func() (*struct{}, error) {
		return nil, s.placeBidOnce(ctx, bidderID, listingID, price)
	})
	if err != nil {
		return nil, err
	}
	return s.GetListing(ctx, bidderID, listingID)
}

func (s *MarketService) placeBidOnce(ctx context.Context, bidderID, listingID string, price decimal.Decimal) error {
	session, err := s.beginMarketplace(ctx, bidderID)
	defer session.close()
	if err != nil {
		return err
	}
	listing, err := s.repository.LockListing(session.txCtx, listingID)
	if err != nil {
		return err
	}
	if listing.SellerID == bidderID {
		return ErrOwnListing
	}
	if listing.Status != ListingOpen {
		return ErrListingClosed
	}
	if listing.Ended {
		return ErrListingEnded
	}
	if listing.MinPrice.Valid && price.LessThan(listing.MinPrice.Decimal) {
		return invalidf("bid must be at least ₹%s per kg", listing.MinPrice.Decimal.String())
	}
	if listing.HighestBidPrice.Valid {
		highest := listing.HighestBidPrice.Decimal
		if listing.HighestBidderID == bidderID && price.Equal(highest) {
			// A retry of a bid that already won its place.
			return nil
		}
		if !price.GreaterThan(highest) {
			return invalidf("bid must be higher than ₹%s per kg", highest.String())
		}
	}
	if err = s.repository.InsertBid(session.txCtx, &Bid{
		ID:        ksuid.New().String(),
		ListingID: listingID,
		BidderID:  bidderID,
		Price:     price,
	}); err != nil {
		return err
	}
	return session.commit()
}

func (s *MarketService) CloseListing(ctx context.Context, sellerID, listingID string) (*ListingView, error) {
	_, err := withRetry(ctx, s, "CLOSE_LISTING", func() (*struct{}, error) {
		session, err := s.beginMarketplace(ctx, sellerID)
		defer session.close()
		if err != nil {
			return nil, err
		}
		listing, err := s.lockOwnListing(session.txCtx, sellerID, listingID)
		if err != nil {
			return nil, err
		}
		if !listing.HighestBidPrice.Valid {
			return nil, ErrNoBids
		}
		if err = s.sellToHighestBidder(session.txCtx, listing); err != nil {
			return nil, err
		}
		return nil, session.commit()
	})
	if err != nil {
		return nil, err
	}
	return s.GetListing(ctx, sellerID, listingID)
}

func (s *MarketService) CancelListing(ctx context.Context, sellerID, listingID string) (*ListingView, error) {
	_, err := withRetry(ctx, s, "CANCEL_LISTING", func() (*struct{}, error) {
		session, err := s.beginMarketplace(ctx, sellerID)
		defer session.close()
		if err != nil {
			return nil, err
		}
		listing, err := s.lockOwnListing(session.txCtx, sellerID, listingID)
		if err != nil {
			return nil, err
		}
		// Once the time is up, the highest bid has won.
		if listing.Ended && listing.HighestBidPrice.Valid {
			return nil, ErrListingEnded
		}
		if err = s.releaseListing(session.txCtx, listing, ListingCancelled); err != nil {
			return nil, err
		}
		return nil, session.commit()
	})
	if err != nil {
		return nil, err
	}
	return s.GetListing(ctx, sellerID, listingID)
}

func (s *MarketService) SettleDueListings(ctx context.Context) (int, error) {
	ids, err := s.repository.DueListingIDs(ctx, expirySweepBatch)
	if err != nil {
		return 0, err
	}
	settled := 0
	for _, id := range ids {
		done, err := withRetry(ctx, s, "EXPIRE_LISTING", func() (*bool, error) {
			return s.settleDueOnce(ctx, id)
		})
		if err != nil {
			// One bad listing must not keep the others from closing.
			s.logger.Service().Error().Err(err).Str("listing_id", id).Msg("could not close an expired listing; will retry")
			continue
		}
		if *done {
			settled++
		}
	}
	return settled, nil
}

func (s *MarketService) settleDueOnce(ctx context.Context, listingID string) (*bool, error) {
	done := false
	txCtx, tx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	session := &tradeSession{tx: tx, txCtx: txCtx}
	defer session.close()
	listing, err := s.repository.LockListing(txCtx, listingID)
	if err != nil {
		return nil, err
	}
	if listing.Status != ListingOpen || !listing.Ended {
		return &done, nil // another server or the seller got here first
	}
	if listing.HighestBidPrice.Valid {
		err = s.sellToHighestBidder(txCtx, listing)
	} else {
		err = s.releaseListing(txCtx, listing, ListingExpired)
	}
	if err != nil {
		return nil, err
	}
	if err = session.commit(); err != nil {
		return nil, err
	}
	done = true
	return &done, nil
}

// RunExpirySweeper closes due listings until ctx ends.
func RunExpirySweeper(ctx context.Context, service MarketplaceService, interval time.Duration, onError func(error)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if _, err := service.SettleDueListings(ctx); err != nil && ctx.Err() == nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *MarketService) GetListing(ctx context.Context, viewerID, listingID string) (*ListingView, error) {
	if err := s.repository.EnsureMerchant(ctx, viewerID); err != nil {
		return nil, err
	}
	view, err := s.repository.GetListingView(ctx, viewerID, listingID)
	if err != nil {
		return nil, err
	}
	if view.Lots, err = s.repository.ListListingLots(ctx, []string{listingID}); err != nil {
		return nil, err
	}
	if view.Bids, err = s.repository.ListBids(ctx, listingID); err != nil {
		return nil, err
	}
	return view, nil
}

func (s *MarketService) ListListings(ctx context.Context, viewerID string, filter ListingFilter) ([]*ListingView, error) {
	switch filter.Scope {
	case "":
		filter.Scope = ListingScopeOpen
	case ListingScopeOpen, ListingScopeMine, ListingScopeBids:
	default:
		return nil, invalidf("scope must be OPEN, MINE or BIDS")
	}
	if filter.Take == 0 || filter.Take > maxListingPage {
		filter.Take = maxListingPage
	}
	if err := s.repository.EnsureMerchant(ctx, viewerID); err != nil {
		return nil, err
	}
	views, err := s.repository.ListListingViews(ctx, viewerID, filter)
	if err != nil || len(views) == 0 {
		return views, err
	}
	ids := make([]string, len(views))
	byID := make(map[string]*ListingView, len(views))
	for i, view := range views {
		ids[i] = view.ID
		byID[view.ID] = view
	}
	lots, err := s.repository.ListListingLots(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, lot := range lots {
		byID[lot.ListingID].Lots = append(byID[lot.ListingID].Lots, lot)
	}
	return views, nil
}

// --- shared steps. Lock order is always listing, then positions, then lots. ---

func (s *MarketService) beginMarketplace(ctx context.Context, userID string) (*tradeSession, error) {
	txCtx, tx, err := s.repository.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	session := &tradeSession{tx: tx, txCtx: txCtx}
	return session, s.repository.EnsureMerchant(txCtx, userID)
}

func (ts *tradeSession) commit() error {
	if err := runBeforeCommit(ts.txCtx); err != nil {
		return err
	}
	if err := ts.tx.Commit(); err != nil {
		return err
	}
	ts.committed = true
	return nil
}

func (s *MarketService) lockOwnListing(txCtx context.Context, sellerID, listingID string) (*Listing, error) {
	listing, err := s.repository.LockListing(txCtx, listingID)
	if err != nil {
		return nil, err
	}
	if listing.SellerID != sellerID {
		return nil, ErrNotListingOwner
	}
	if listing.Status != ListingOpen {
		return nil, ErrListingClosed
	}
	return listing, nil
}

// lockInventory locks the position, then its lots, and checks that they agree.
func (s *MarketService) lockInventory(txCtx context.Context, userID, gradeID string) ([]*BuyLot, error) {
	pos, err := s.repository.LockPosition(txCtx, userID, gradeID)
	if errors.Is(err, sql.ErrNoRows) {
		pos, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	lots, err := s.repository.GetOpenBuyLots(txCtx, userID, gradeID)
	if err != nil {
		return nil, err
	}
	return lots, inventoryConsistent(pos, lots)
}

func (s *MarketService) releaseListing(txCtx context.Context, listing *Listing, status string) error {
	if _, err := s.lockInventory(txCtx, listing.SellerID, listing.SpiceGradeID); err != nil {
		return err
	}
	offered, err := s.repository.ListListingLots(txCtx, []string{listing.ID})
	if err != nil {
		return err
	}
	for _, lot := range offered {
		if err := s.repository.ReleaseLotQty(txCtx, lot.BuyLotID, lot.Quantity); err != nil {
			return err
		}
	}
	return s.repository.FinishListing(txCtx, listing.ID, status, "", "")
}

// sellToHighestBidder books the SELL for the seller out of exactly the listed
// purchases, and the BUY for the winner, in the caller's transaction.
func (s *MarketService) sellToHighestBidder(txCtx context.Context, listing *Listing) error {
	// Two deals between the same merchants take the position locks in one order.
	users := []string{listing.SellerID, listing.HighestBidderID}
	sort.Strings(users)
	inventory := make(map[string][]*BuyLot, 2)
	for _, userID := range users {
		lots, err := s.lockInventory(txCtx, userID, listing.SpiceGradeID)
		if err != nil {
			return err
		}
		inventory[userID] = lots
	}

	offered, err := s.repository.ListListingLots(txCtx, []string{listing.ID})
	if err != nil {
		return err
	}
	price := listing.HighestBidPrice.Decimal
	sellerLots := lotsByID(inventory[listing.SellerID])
	allocs := make([]FIFOAllocation, 0, len(offered))
	for _, lot := range offered {
		owned := sellerLots[lot.BuyLotID]
		if owned == nil {
			return ErrInsufficientLotQty
		}
		allocs = append(allocs, allocateLot(owned, lot.Quantity, price))
	}

	trade := TradeRequest{SpiceGradeID: listing.SpiceGradeID, Quantity: listing.Quantity, Price: price}
	trade.UserID = listing.SellerID
	sell, err := s.recordSell(txCtx, trade, allocs, s.repository.DeductReservedLotQty)
	if err != nil {
		return err
	}
	trade.UserID = listing.HighestBidderID
	buy, err := s.recordBuy(txCtx, trade)
	if err != nil {
		return err
	}
	if err := s.repository.FinishListing(txCtx, listing.ID, ListingSold, sell.ID, buy.ID); err != nil {
		return err
	}
	// Refuse to commit a deal that leaves either ledger inconsistent.
	for _, userID := range users {
		if _, err := s.lockInventory(txCtx, userID, listing.SpiceGradeID); err != nil {
			return err
		}
	}
	return nil
}

func lotsByID(lots []*BuyLot) map[string]*BuyLot {
	out := make(map[string]*BuyLot, len(lots))
	for _, lot := range lots {
		out[lot.ID] = lot
	}
	return out
}
