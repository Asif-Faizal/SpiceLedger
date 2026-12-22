package market

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/segmentio/ksuid"
	"github.com/shopspring/decimal"
)

// merchant adds another merchant that trades the same grade as f.
func (f *fixture) merchant(name string) *fixture {
	f.t.Helper()
	id := ksuid.New().String()
	if _, err := f.db.Exec(`INSERT INTO accounts (id, name, user_type, email, password) VALUES (?, ?, 'merchant', ?, 'x')`,
		id, name, id+"@test.local"); err != nil {
		f.t.Fatal(err)
	}
	other := *f
	other.userID = id
	return &other
}

func (f *fixture) lots() []*BuyLot {
	f.t.Helper()
	lots, err := f.svc.GetSellableLots(context.Background(), f.userID, f.gradeID)
	if err != nil {
		f.t.Fatal(err)
	}
	return lots
}

func (f *fixture) list(req CreateListingRequest) *ListingView {
	f.t.Helper()
	req.SellerID, req.SpiceGradeID = f.userID, f.gradeID
	view, err := f.svc.CreateListing(context.Background(), req)
	if err != nil {
		f.t.Fatal(err)
	}
	return view
}

func (f *fixture) bid(listingID, price string) error {
	_, err := f.svc.PlaceBid(context.Background(), f.userID, listingID, d(price))
	return err
}

func (f *fixture) mustBid(listingID, price string) {
	f.t.Helper()
	if err := f.bid(listingID, price); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) expire(listingID string) {
	f.t.Helper()
	if _, err := f.db.Exec(`UPDATE market_listings SET expires_at = UTC_TIMESTAMP() - INTERVAL 1 SECOND WHERE id = ?`, listingID); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) view(listingID string) *ListingView {
	f.t.Helper()
	view, err := f.svc.GetListing(context.Background(), f.userID, listingID)
	if err != nil {
		f.t.Fatal(err)
	}
	return view
}

func (f *fixture) reserved() decimal.Decimal {
	f.t.Helper()
	return sumReserved(f.lots())
}

// noDiscrepancies runs the reconciler for these merchants only.
func (f *fixture) noDiscrepancies(users ...*fixture) {
	f.t.Helper()
	rows, err := f.svc.ReconcileInventory(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	for _, row := range rows {
		for _, u := range users {
			if row.UserID == u.userID {
				f.t.Fatalf("discrepancy %+v", row)
			}
		}
	}
}

func eq(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Fatalf("%s = %s, want %s", what, got, want)
	}
}

// A listing of the two newest purchases must sell those, not the oldest lot.
func TestListingSellsTheListedPurchases(t *testing.T) {
	seller := newFixture(t)
	low, high := seller.merchant("Low"), seller.merchant("High")
	seller.buy("10", "100", "2026-01-01", "")
	seller.buy("20", "110", "2026-01-05", "")
	seller.buy("30", "120", "2026-01-09", "")
	lots := seller.lots()

	listing := seller.list(CreateListingRequest{Lots: []ListingLotRequest{
		{BuyLotID: lots[2].ID, Quantity: d("30")},
		{BuyLotID: lots[1].ID, Quantity: d("5.5")},
	}})
	eq(t, "listed quantity", listing.Quantity, "35.5")
	if len(listing.Lots) != 2 ||
		formatDay(listing.Lots[0].PurchaseDate) != "2026-01-05" || !listing.Lots[0].Quantity.Equal(d("5.5")) ||
		formatDay(listing.Lots[1].PurchaseDate) != "2026-01-09" || !listing.Lots[1].Quantity.Equal(d("30")) {
		t.Fatalf("lots = %+v %+v", listing.Lots[0], listing.Lots[1])
	}
	eq(t, "position while listed", seller.position().TotalQty, "60")

	low.mustBid(listing.ID, "130")
	high.mustBid(listing.ID, "140.25")
	sold, err := seller.svc.CloseListing(context.Background(), seller.userID, listing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sold.Status != ListingSold || sold.HighestBidder != "High" || sold.ClosedAt == nil {
		t.Fatalf("sold = %+v", sold)
	}

	pos := seller.position()
	eq(t, "seller qty", pos.TotalQty, "24.5")
	eq(t, "seller cost", pos.TotalCost, "2595")          // 10×100 + 14.5×110
	eq(t, "seller realized", pos.RealizedPnL, "773.875") // 30×20.25 + 5.5×30.25
	left := seller.lots()
	eq(t, "oldest lot", left[0].RemainingQty, "10")
	eq(t, "partly listed lot", left[1].RemainingQty, "14.5")
	eq(t, "reserved", seller.reserved(), "0")

	won := high.position()
	eq(t, "winner qty", won.TotalQty, "35.5")
	eq(t, "winner cost", won.TotalCost, "4978.875")
	if low.countTx("BUY") != 0 {
		t.Fatal("the losing bidder was charged")
	}
	seller.noDiscrepancies(seller, high)

	if _, err := seller.svc.CloseListing(context.Background(), seller.userID, listing.ID); !errors.Is(err, ErrListingClosed) {
		t.Fatalf("second close err = %v", err)
	}
	if seller.countTx("SELL") != 1 || high.countTx("BUY") != 1 {
		t.Fatal("the deal was booked more than once")
	}
}

func TestListedStockCannotBeSoldOrListedAgain(t *testing.T) {
	seller := newFixture(t)
	seller.buy("10", "100", "2026-01-01", "")
	seller.buy("10", "100", "2026-01-02", "")
	lots := seller.lots()
	listing := seller.list(CreateListingRequest{Lots: []ListingLotRequest{{BuyLotID: lots[0].ID, Quantity: d("8")}}})

	if _, err := seller.sell("12.5", "150", "2026-01-03", ""); !errors.Is(err, ErrInsufficientInventory) || !strings.Contains(err.Error(), "marketplace") {
		t.Fatalf("sell of listed stock err = %v", err)
	}
	_, err := seller.svc.CreateListing(context.Background(), CreateListingRequest{
		SellerID: seller.userID, SpiceGradeID: seller.gradeID,
		Lots: []ListingLotRequest{{BuyLotID: lots[0].ID, Quantity: d("3")}},
	})
	if !errors.Is(err, ErrLotUnavailable) {
		t.Fatalf("double listing err = %v", err)
	}
	// 2 free kg of the first lot, then the second lot.
	if _, err := seller.sell("12", "150", "2026-01-03", ""); err != nil {
		t.Fatal(err)
	}
	eq(t, "reserved after sale", seller.reserved(), "8")

	if _, err := seller.svc.CancelListing(context.Background(), seller.userID, listing.ID); err != nil {
		t.Fatal(err)
	}
	eq(t, "reserved after cancel", seller.reserved(), "0")
	if _, err := seller.sell("8", "150", "2026-01-04", ""); err != nil {
		t.Fatal(err)
	}
	seller.noDiscrepancies(seller)
}

func TestBidRules(t *testing.T) {
	seller := newFixture(t)
	a, b := seller.merchant("A"), seller.merchant("B")
	seller.buy("10", "100", "2026-01-01", "")
	min := d("120")
	listing := seller.list(CreateListingRequest{
		MinPrice: &min,
		Lots:     []ListingLotRequest{{BuyLotID: seller.lots()[0].ID, Quantity: d("10")}},
	})

	if err := seller.bid(listing.ID, "200"); !errors.Is(err, ErrOwnListing) {
		t.Fatalf("own bid err = %v", err)
	}
	if _, err := seller.svc.CloseListing(context.Background(), seller.userID, listing.ID); !errors.Is(err, ErrNoBids) {
		t.Fatalf("close without bids err = %v", err)
	}
	var ve *ValidationError
	if err := a.bid(listing.ID, "119.99"); !errors.As(err, &ve) {
		t.Fatalf("below minimum err = %v", err)
	}
	a.mustBid(listing.ID, "120")
	a.mustBid(listing.ID, "120") // retry of the same bid
	if err := b.bid(listing.ID, "120"); !errors.As(err, &ve) {
		t.Fatalf("equal bid err = %v", err)
	}
	b.mustBid(listing.ID, "121")
	if got := b.view(listing.ID); got.BidCount != 2 || len(got.Bids) != 2 || got.HighestBidderID != b.userID {
		t.Fatalf("listing = %+v", got)
	}
	if _, err := a.svc.CloseListing(context.Background(), a.userID, listing.ID); !errors.Is(err, ErrNotListingOwner) {
		t.Fatalf("close by a bidder err = %v", err)
	}
	if _, err := a.svc.CancelListing(context.Background(), a.userID, listing.ID); !errors.Is(err, ErrNotListingOwner) {
		t.Fatalf("cancel by a bidder err = %v", err)
	}
	if _, err := seller.svc.CancelListing(context.Background(), seller.userID, listing.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.bid(listing.ID, "500"); !errors.Is(err, ErrListingClosed) {
		t.Fatalf("bid after cancel err = %v", err)
	}
}

func TestExpirySellsToHighestBidderOrFreesStock(t *testing.T) {
	seller := newFixture(t)
	buyer := seller.merchant("Buyer")
	seller.buy("10", "100", "2026-01-01", "")
	lotID := seller.lots()[0].ID
	at := time.Now().Add(time.Hour)
	withBid := seller.list(CreateListingRequest{ExpiresAt: &at, Lots: []ListingLotRequest{{BuyLotID: lotID, Quantity: d("4")}}})
	noBid := seller.list(CreateListingRequest{ExpiresAt: &at, Lots: []ListingLotRequest{{BuyLotID: lotID, Quantity: d("6")}}})
	buyer.mustBid(withBid.ID, "130")

	if _, err := seller.svc.SettleDueListings(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := seller.view(withBid.ID); got.Status != ListingOpen || got.Ended {
		t.Fatalf("closed too early: %+v", got.Listing)
	}

	seller.expire(withBid.ID)
	seller.expire(noBid.ID)
	if err := buyer.bid(withBid.ID, "200"); !errors.Is(err, ErrListingEnded) {
		t.Fatalf("late bid err = %v", err)
	}
	if _, err := seller.svc.CancelListing(context.Background(), seller.userID, withBid.ID); !errors.Is(err, ErrListingEnded) {
		t.Fatalf("cancel after a winning bid err = %v", err)
	}

	// Several servers may sweep at once. The deal must be booked once.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := seller.svc.SettleDueListings(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if got := seller.view(withBid.ID).Status; got != ListingSold {
		t.Fatalf("status with a bid = %s", got)
	}
	if got := seller.view(noBid.ID).Status; got != ListingExpired {
		t.Fatalf("status without a bid = %s", got)
	}
	if seller.countTx("SELL") != 1 || buyer.countTx("BUY") != 1 {
		t.Fatal("expiry did not book exactly one deal")
	}
	eq(t, "buyer qty", buyer.position().TotalQty, "4")
	eq(t, "reserved", seller.reserved(), "0")
	eq(t, "seller qty", seller.position().TotalQty, "6")
	seller.noDiscrepancies(seller, buyer)
}

func TestConcurrentBidsKeepOneHighest(t *testing.T) {
	seller := newFixture(t)
	seller.buy("1", "100", "2026-01-01", "")
	listing := seller.list(CreateListingRequest{Lots: []ListingLotRequest{{BuyLotID: seller.lots()[0].ID, Quantity: d("1")}}})
	var wg sync.WaitGroup
	for i := range 12 {
		m := seller.merchant(fmt.Sprintf("M%d", i))
		wg.Add(1)
		go func() {
			defer wg.Done()
			var ve *ValidationError
			if err := m.bid(listing.ID, fmt.Sprint(101+i)); err != nil && !errors.As(err, &ve) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	got := seller.view(listing.ID)
	eq(t, "highest", got.HighestBidPrice.Decimal, "112")
	if got.HighestBidder != "M11" || got.BidCount != len(got.Bids) || !got.Bids[0].Price.Equal(d("112")) {
		t.Fatalf("listing = %+v", got)
	}
}

// A sale of the same lot must not race a new listing into overselling it.
func TestConcurrentSellAndList(t *testing.T) {
	seller := newFixture(t)
	seller.buy("10", "100", "2026-01-01", "")
	lotID := seller.lots()[0].ID
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	try := func(fn func() error) {
		defer wg.Done()
		err := fn()
		mu.Lock()
		defer mu.Unlock()
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrInsufficientInventory) && !errors.Is(err, ErrLotUnavailable) {
			t.Error(err)
		}
	}
	for range 4 {
		wg.Add(2)
		go try(func() error { _, err := seller.sell("6", "120", "2026-01-02", ""); return err })
		go try(func() error {
			_, err := seller.svc.CreateListing(context.Background(), CreateListingRequest{
				SellerID: seller.userID, SpiceGradeID: seller.gradeID,
				Lots: []ListingLotRequest{{BuyLotID: lotID, Quantity: d("6")}},
			})
			return err
		})
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d of the competing requests succeeded, want 1", ok)
	}
	seller.noDiscrepancies(seller)
}

// Two merchants close deals with each other at the same time.
func TestCrossedDealsDoNotDeadlock(t *testing.T) {
	a := newFixture(t)
	b := a.merchant("B")
	a.buy("5", "100", "2026-01-01", "")
	b.buy("5", "100", "2026-01-01", "")
	for range 5 {
		la := a.list(CreateListingRequest{Lots: []ListingLotRequest{{BuyLotID: a.lots()[0].ID, Quantity: d("1")}}})
		lb := b.list(CreateListingRequest{Lots: []ListingLotRequest{{BuyLotID: b.lots()[0].ID, Quantity: d("1")}}})
		b.mustBid(la.ID, "110")
		a.mustBid(lb.ID, "110")
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := a.svc.CloseListing(context.Background(), a.userID, la.ID); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := b.svc.CloseListing(context.Background(), b.userID, lb.ID); err != nil {
				t.Error(err)
			}
		}()
		wg.Wait()
	}
	eq(t, "a qty", a.position().TotalQty, "5")
	eq(t, "b qty", b.position().TotalQty, "5")
	a.noDiscrepancies(a, b)
}

func TestFailedDealRollsBack(t *testing.T) {
	seller := newFixture(t)
	buyer := seller.merchant("Buyer")
	seller.buy("10", "100", "2026-01-01", "")
	listing := seller.list(CreateListingRequest{Lots: []ListingLotRequest{{BuyLotID: seller.lots()[0].ID, Quantity: d("10")}}})
	buyer.mustBid(listing.ID, "120")
	ctx := withBeforeCommit(context.Background(), func() error { return errors.New("simulated crash") })
	if _, err := seller.svc.CloseListing(ctx, seller.userID, listing.ID); err == nil {
		t.Fatal("expected the crash")
	}
	if seller.view(listing.ID).Status != ListingOpen || seller.countTx("SELL") != 0 || buyer.countTx("BUY") != 0 {
		t.Fatal("a failed deal left something behind")
	}
	eq(t, "reserved", seller.reserved(), "10")
}

func TestCreateListingChecks(t *testing.T) {
	seller := newFixture(t)
	other := seller.merchant("Other")
	seller.buy("10", "100", "2026-01-01", "")
	lot := ListingLotRequest{BuyLotID: seller.lots()[0].ID, Quantity: d("2")}
	past, far := time.Now().Add(-time.Minute), time.Now().Add(91*24*time.Hour)
	zero := d("0")
	for name, req := range map[string]CreateListingRequest{
		"no lots":       {},
		"same lot":      {Lots: []ListingLotRequest{lot, lot}},
		"past expiry":   {Lots: []ListingLotRequest{lot}, ExpiresAt: &past},
		"far expiry":    {Lots: []ListingLotRequest{lot}, ExpiresAt: &far},
		"zero minimum":  {Lots: []ListingLotRequest{lot}, MinPrice: &zero},
		"zero quantity": {Lots: []ListingLotRequest{{BuyLotID: lot.BuyLotID}}},
	} {
		req.SellerID, req.SpiceGradeID = seller.userID, seller.gradeID
		var ve *ValidationError
		if _, err := seller.svc.CreateListing(context.Background(), req); !errors.As(err, &ve) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := seller.svc.CreateListing(context.Background(), CreateListingRequest{
		SellerID: other.userID, SpiceGradeID: seller.gradeID, Lots: []ListingLotRequest{lot},
	}); !errors.Is(err, ErrLotUnavailable) {
		t.Fatalf("listing someone else's stock err = %v", err)
	}
	if _, err := seller.svc.ListListings(context.Background(), "acc_admin_00000000000000001", ListingFilter{}); !errors.Is(err, ErrMerchantOnly) {
		t.Fatalf("admin err = %v", err)
	}

	first := seller.list(CreateListingRequest{Lots: []ListingLotRequest{lot}, IdempotencyKey: "same-key"})
	again := seller.list(CreateListingRequest{Lots: []ListingLotRequest{lot}, IdempotencyKey: "same-key"})
	if first.ID != again.ID {
		t.Fatal("a retry created a second listing")
	}
	eq(t, "reserved", seller.reserved(), "2")
}

func TestListingScopesAndPrivacy(t *testing.T) {
	seller := newFixture(t)
	bidder, stranger := seller.merchant("Bidder"), seller.merchant("Stranger")
	seller.buy("10", "87.6543", "2026-01-01", "")
	listing := seller.list(CreateListingRequest{Lots: []ListingLotRequest{{BuyLotID: seller.lots()[0].ID, Quantity: d("10")}}})
	bidder.mustBid(listing.ID, "150")

	has := func(f *fixture, scope string) bool {
		views, err := f.svc.ListListings(context.Background(), f.userID, ListingFilter{Scope: scope})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range views {
			if v.ID == listing.ID {
				return len(v.Lots) == 1
			}
		}
		return false
	}
	if has(seller, ListingScopeOpen) || !has(seller, ListingScopeMine) || !has(stranger, ListingScopeOpen) ||
		!has(bidder, ListingScopeBids) || has(stranger, ListingScopeBids) {
		t.Fatal("a listing appears in the wrong tab")
	}

	forSeller := toProtoListing(seller.view(listing.ID), seller.userID)
	forBidder := toProtoListing(bidder.view(listing.ID), bidder.userID)
	forStranger := toProtoListing(stranger.view(listing.ID), stranger.userID)
	if forSeller.BuyerName != "Bidder" || forSeller.Bids[0].BidderName != "Bidder" || !forSeller.IsMine {
		t.Fatalf("seller view = %v", forSeller)
	}
	if !forBidder.IsHighestBidder || forBidder.MyBestBid != "150" || !forBidder.Bids[0].IsMine {
		t.Fatalf("bidder view = %v", forBidder)
	}
	if forStranger.BuyerName != "" || forStranger.Bids[0].BidderName != "" || forStranger.HighestBid != "150" || forStranger.IsHighestBidder {
		t.Fatalf("stranger view = %v", forStranger)
	}
	for _, v := range []string{forBidder.String(), forStranger.String()} {
		if strings.Contains(v, "87.65") {
			t.Fatal("the seller's purchase price leaked")
		}
	}
}
