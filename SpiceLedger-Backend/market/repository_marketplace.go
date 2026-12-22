package market

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type MarketplaceRepository interface {
	// EnsureMerchant rejects a missing account and an admin account.
	EnsureMerchant(ctx context.Context, userID string) error
	// ReadOpenBuyLots is GetOpenBuyLots without locks, for display.
	ReadOpenBuyLots(ctx context.Context, userID, gradeID string) ([]*BuyLot, error)

	ReserveLotQty(ctx context.Context, lotID string, qty decimal.Decimal) error
	ReleaseLotQty(ctx context.Context, lotID string, qty decimal.Decimal) error
	// DeductReservedLotQty sells stock that a listing had reserved.
	DeductReservedLotQty(ctx context.Context, lotID string, qty decimal.Decimal) error

	InsertListing(ctx context.Context, listing *Listing, idempotencyKey string) error
	InsertListingLot(ctx context.Context, lot *ListingLot) error
	// FindListingByKey returns "" when the seller has not used the key.
	FindListingByKey(ctx context.Context, sellerID, key string) (string, error)
	LockListing(ctx context.Context, id string) (*Listing, error)
	// InsertBid stores the bid and makes it the highest. The caller holds the
	// listing lock and has checked the price.
	InsertBid(ctx context.Context, bid *Bid) error
	FinishListing(ctx context.Context, id, status, sellTxnID, buyTxnID string) error
	DueListingIDs(ctx context.Context, limit int) ([]string, error)

	GetListingView(ctx context.Context, viewerID, id string) (*ListingView, error)
	ListListingViews(ctx context.Context, viewerID string, filter ListingFilter) ([]*ListingView, error)
	ListListingLots(ctx context.Context, listingIDs []string) ([]*ListingLot, error)
	ListBids(ctx context.Context, listingID string) ([]*Bid, error)
}

func (r *MysqlRepository) exec(ctx context.Context, name, query string, args ...any) (sql.Result, error) {
	if err := r.requireTx(ctx); err != nil {
		return nil, err
	}
	start := time.Now()
	res, err := r.dbFromContext(ctx).ExecContext(ctx, query, args...)
	r.logQuery(name, query, start, err)
	return res, err
}

func (r *MysqlRepository) execOne(ctx context.Context, ifNone error, name, query string, args ...any) error {
	res, err := r.exec(ctx, name, query, args...)
	if err != nil {
		return err
	}
	return oneRow(res, ifNone)
}

func (r *MysqlRepository) query(ctx context.Context, name, query string, args []any, scan func(*sql.Rows) error) error {
	start := time.Now()
	rows, err := r.dbFromContext(ctx).QueryContext(ctx, query, args...)
	r.logQuery(name, query, start, err)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r *MysqlRepository) EnsureMerchant(ctx context.Context, userID string) error {
	var userType string
	err := r.dbFromContext(ctx).QueryRowContext(ctx, `SELECT user_type FROM accounts WHERE id = ?`, userID).Scan(&userType)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if userType != "merchant" {
		return ErrMerchantOnly
	}
	return nil
}

func (r *MysqlRepository) ReadOpenBuyLots(ctx context.Context, userID, gradeID string) ([]*BuyLot, error) {
	var lots []*BuyLot
	err := r.query(ctx, "ReadOpenBuyLots", `
		SELECT id, transaction_id, user_id, spice_grade_id, original_qty, remaining_qty, reserved_qty, price, trade_date, created_at
		FROM buy_lots
		WHERE user_id = ? AND spice_grade_id = ? AND remaining_qty > 0
		ORDER BY trade_date ASC, id ASC`, []any{userID, gradeID}, func(rows *sql.Rows) error {
		lot, err := scanBuyLot(rows)
		lots = append(lots, lot)
		return err
	})
	return lots, err
}

func (r *MysqlRepository) ReserveLotQty(ctx context.Context, lotID string, qty decimal.Decimal) error {
	return r.execOne(ctx, ErrLotUnavailable, "ReserveLotQty",
		`UPDATE buy_lots SET reserved_qty = reserved_qty + ? WHERE id = ? AND remaining_qty - reserved_qty >= ?`,
		qty, lotID, qty)
}

func (r *MysqlRepository) ReleaseLotQty(ctx context.Context, lotID string, qty decimal.Decimal) error {
	return r.execOne(ctx, ErrInsufficientLotQty, "ReleaseLotQty",
		`UPDATE buy_lots SET reserved_qty = reserved_qty - ? WHERE id = ? AND reserved_qty >= ?`,
		qty, lotID, qty)
}

func (r *MysqlRepository) DeductReservedLotQty(ctx context.Context, lotID string, qty decimal.Decimal) error {
	return r.execOne(ctx, ErrInsufficientLotQty, "DeductReservedLotQty",
		`UPDATE buy_lots SET reserved_qty = reserved_qty - ?, remaining_qty = remaining_qty - ?
		 WHERE id = ? AND reserved_qty >= ?`,
		qty, qty, lotID, qty)
}

func (r *MysqlRepository) InsertListing(ctx context.Context, l *Listing, idempotencyKey string) error {
	return r.execOne(ctx, nil, "InsertListing", `
		INSERT INTO market_listings
		  (id, seller_id, spice_grade_id, quantity, min_price, status, expires_at, idempotency_key, created_at)
		VALUES (?, ?, ?, ?, ?, 'open', ?, NULLIF(?, ''), UTC_TIMESTAMP())`,
		l.ID, l.SellerID, l.SpiceGradeID, l.Quantity, l.MinPrice, l.ExpiresAt, idempotencyKey)
}

func (r *MysqlRepository) InsertListingLot(ctx context.Context, lot *ListingLot) error {
	return r.execOne(ctx, nil, "InsertListingLot", `
		INSERT INTO market_listing_lots (listing_id, buy_lot_id, quantity, purchase_date)
		VALUES (?, ?, ?, ?)`,
		lot.ListingID, lot.BuyLotID, lot.Quantity, lot.PurchaseDate.Format("2006-01-02"))
}

func (r *MysqlRepository) FindListingByKey(ctx context.Context, sellerID, key string) (string, error) {
	var id string
	// A locking read sees a listing committed after this transaction's snapshot.
	err := r.dbFromContext(ctx).QueryRowContext(ctx,
		`SELECT id FROM market_listings WHERE seller_id = ? AND idempotency_key = ? FOR SHARE`, sellerID, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

const listingColumns = `l.id, l.seller_id, l.spice_grade_id, l.quantity, l.min_price, l.status, l.expires_at,
	l.highest_bid_price, IFNULL(l.highest_bidder_id, ''), l.bid_count, l.created_at, l.closed_at,
	IFNULL(l.expires_at <= UTC_TIMESTAMP(), 0)`

func listingDest(l *Listing) []any {
	return []any{&l.ID, &l.SellerID, &l.SpiceGradeID, &l.Quantity, &l.MinPrice, &l.Status, &l.ExpiresAt,
		&l.HighestBidPrice, &l.HighestBidderID, &l.BidCount, &l.CreatedAt, &l.ClosedAt, &l.Ended}
}

func (r *MysqlRepository) LockListing(ctx context.Context, id string) (*Listing, error) {
	if err := r.requireTx(ctx); err != nil {
		return nil, err
	}
	l := &Listing{}
	err := r.dbFromContext(ctx).QueryRowContext(ctx,
		`SELECT `+listingColumns+` FROM market_listings l WHERE l.id = ? FOR UPDATE`, id).Scan(listingDest(l)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrListingNotFound
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (r *MysqlRepository) InsertBid(ctx context.Context, bid *Bid) error {
	if err := r.execOne(ctx, nil, "InsertBid", `
		INSERT INTO market_bids (id, listing_id, bidder_id, price, created_at)
		VALUES (?, ?, ?, ?, UTC_TIMESTAMP())`,
		bid.ID, bid.ListingID, bid.BidderID, bid.Price); err != nil {
		return err
	}
	return r.execOne(ctx, ErrListingClosed, "SetHighestBid", `
		UPDATE market_listings
		SET highest_bid_price = ?, highest_bidder_id = ?, bid_count = bid_count + 1
		WHERE id = ? AND status = 'open' AND (highest_bid_price IS NULL OR highest_bid_price < ?)`,
		bid.Price, bid.BidderID, bid.ListingID, bid.Price)
}

func (r *MysqlRepository) FinishListing(ctx context.Context, id, status, sellTxnID, buyTxnID string) error {
	return r.execOne(ctx, ErrListingClosed, "FinishListing", `
		UPDATE market_listings
		SET status = ?, closed_at = UTC_TIMESTAMP(),
		    sell_transaction_id = NULLIF(?, ''), buy_transaction_id = NULLIF(?, '')
		WHERE id = ? AND status = 'open'`,
		status, sellTxnID, buyTxnID, id)
}

func (r *MysqlRepository) DueListingIDs(ctx context.Context, limit int) ([]string, error) {
	var ids []string
	err := r.query(ctx, "DueListingIDs", `
		SELECT id FROM market_listings
		WHERE status = 'open' AND expires_at <= UTC_TIMESTAMP()
		ORDER BY expires_at, id LIMIT ?`, []any{limit}, func(rows *sql.Rows) error {
		var id string
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
	return ids, err
}

const listingViewQuery = `
	SELECT ` + listingColumns + `,
	       p.id, p.name, g.name, IFNULL(seller.name, ''), IFNULL(md.city, ''), IFNULL(bidder.name, ''),
	       (SELECT MAX(b.price) FROM market_bids b WHERE b.listing_id = l.id AND b.bidder_id = ?)
	FROM market_listings l
	JOIN grade g ON g.id = l.spice_grade_id
	JOIN products p ON p.id = g.product_id
	JOIN accounts seller ON seller.id = l.seller_id
	LEFT JOIN merchant_details md ON md.account_id = l.seller_id
	LEFT JOIN accounts bidder ON bidder.id = l.highest_bidder_id
	WHERE `

func (r *MysqlRepository) listingViews(ctx context.Context, where string, args ...any) ([]*ListingView, error) {
	var views []*ListingView
	err := r.query(ctx, "ListingViews", listingViewQuery+where, args, func(rows *sql.Rows) error {
		v := &ListingView{}
		views = append(views, v)
		return rows.Scan(append(listingDest(&v.Listing),
			&v.ProductID, &v.ProductName, &v.GradeName, &v.SellerName, &v.SellerCity, &v.HighestBidder, &v.ViewerBestPrice)...)
	})
	return views, err
}

func (r *MysqlRepository) GetListingView(ctx context.Context, viewerID, id string) (*ListingView, error) {
	views, err := r.listingViews(ctx, `l.id = ?`, viewerID, id)
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, ErrListingNotFound
	}
	return views[0], nil
}

func (r *MysqlRepository) ListListingViews(ctx context.Context, viewerID string, filter ListingFilter) ([]*ListingView, error) {
	var where string
	args := []any{viewerID, viewerID}
	switch filter.Scope {
	case ListingScopeMine:
		where = `l.seller_id = ?`
	case ListingScopeBids:
		where = `EXISTS (SELECT 1 FROM market_bids mine WHERE mine.listing_id = l.id AND mine.bidder_id = ?)`
	default:
		where = `l.seller_id <> ? AND l.status = 'open' AND (l.expires_at IS NULL OR l.expires_at > UTC_TIMESTAMP())`
	}
	if filter.ProductID != "" {
		where += ` AND p.id = ?`
		args = append(args, filter.ProductID)
	}
	// Open listings first, then newest.
	where += ` ORDER BY l.status = 'open' DESC, l.created_at DESC, l.id DESC LIMIT ? OFFSET ?`
	args = append(args, filter.Take, filter.Skip)
	return r.listingViews(ctx, where, args...)
}

func (r *MysqlRepository) ListListingLots(ctx context.Context, listingIDs []string) ([]*ListingLot, error) {
	if len(listingIDs) == 0 {
		return nil, nil
	}
	args := make([]any, len(listingIDs))
	for i, id := range listingIDs {
		args[i] = id
	}
	var lots []*ListingLot
	err := r.query(ctx, "ListListingLots", `
		SELECT listing_id, buy_lot_id, quantity, purchase_date
		FROM market_listing_lots
		WHERE listing_id IN (?`+strings.Repeat(", ?", len(listingIDs)-1)+`)
		ORDER BY listing_id, purchase_date, buy_lot_id`, args, func(rows *sql.Rows) error {
		lot := &ListingLot{}
		lots = append(lots, lot)
		return rows.Scan(&lot.ListingID, &lot.BuyLotID, &lot.Quantity, &lot.PurchaseDate)
	})
	return lots, err
}

func (r *MysqlRepository) ListBids(ctx context.Context, listingID string) ([]*Bid, error) {
	var bids []*Bid
	err := r.query(ctx, "ListBids", `
		SELECT b.id, b.listing_id, b.bidder_id, IFNULL(a.name, ''), b.price, b.created_at
		FROM market_bids b JOIN accounts a ON a.id = b.bidder_id
		WHERE b.listing_id = ?
		ORDER BY b.price DESC LIMIT 100`, []any{listingID}, func(rows *sql.Rows) error {
		bid := &Bid{}
		bids = append(bids, bid)
		return rows.Scan(&bid.ID, &bid.ListingID, &bid.BidderID, &bid.BidderName, &bid.Price, &bid.CreatedAt)
	})
	return bids, err
}
