package pulse

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/Asif-Faizal/SpiceLedger-Backend/pulse/source"
)

// Outcome of an idempotent upsert.
const (
	Inserted  = "inserted"
	Updated   = "updated"
	Unchanged = "unchanged"
)

// Store is Pulse's MySQL repository. It only touches pulse_* tables.
type Store struct {
	db  *sql.DB
	loc *time.Location
}

// NewStore wraps an open database.
func NewStore(db *sql.DB, loc *time.Location) *Store { return &Store{db: db, loc: loc} }

// Ping checks the database.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func nowUTC() time.Time { return time.Now().UTC() }

func nullDec(d *decimal.Decimal) any {
	if d == nil {
		return nil
	}
	return d.String()
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC()
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ---- sync runs ----

// RunStats accumulates one sync run.
type RunStats struct {
	ID        int64
	Trigger   string
	From, To  time.Time
	Fetched   int
	Inserted  int
	Updated   int
	Unchanged int
	Published int
	Errors    []string
	Pending   []string
}

func (r *RunStats) count(outcome string) {
	switch outcome {
	case Inserted:
		r.Inserted++
	case Updated:
		r.Updated++
	default:
		r.Unchanged++
	}
}

// Status derives the final run status.
func (r *RunStats) Status() string {
	switch {
	case len(r.Errors) == 0:
		return "success"
	case r.Fetched > 0:
		return "partial"
	default:
		return "failed"
	}
}

func (s *Store) CreateRun(ctx context.Context, trigger string, from, to time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO pulse_sync_runs (trigger_type, status, from_date, to_date, started_at) VALUES (?, 'running', ?, ?, ?)`,
		trigger, from.Format(dateLayout), to.Format(dateLayout), nowUTC())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) FinishRun(ctx context.Context, r *RunStats) error {
	errText := strings.Join(r.Errors, "\n")
	if len(errText) > 60000 {
		errText = errText[:60000]
	}
	pending := strings.Join(r.Pending, ",")
	if len(pending) > 512 {
		pending = pending[:512]
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE pulse_sync_runs SET status=?, finished_at=?, records_fetched=?, records_inserted=?, records_updated=?,
		 records_unchanged=?, prices_published=?, error_count=?, pending_dates=?, error=? WHERE id=?`,
		r.Status(), nowUTC(), r.Fetched, r.Inserted, r.Updated, r.Unchanged, r.Published, len(r.Errors), pending, nullStr(errText), r.ID)
	return err
}

// FailStaleRuns marks runs left 'running' by a crash as failed (safe restart).
func (s *Store) FailStaleRuns(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE pulse_sync_runs SET status='failed', finished_at=?, error='interrupted by restart' WHERE status='running'`, nowUTC())
	return err
}

// ---- raw responses ----

func (s *Store) SaveRaw(ctx context.Context, runID int64, raw *source.Raw) (int64, error) {
	var errText any
	if raw.Err != nil {
		errText = raw.Err.Error()
	}
	endpoint := raw.Endpoint
	if len(endpoint) > 512 {
		endpoint = endpoint[:512]
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO pulse_raw_responses (source, endpoint, http_status, body, body_sha256, error, sync_run_id, fetched_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		raw.Source, endpoint, raw.Status, string(raw.Body), raw.Hash(), errText, runID, raw.FetchedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ---- auction data ----

func dayHash(d *source.Day) string {
	var b strings.Builder
	for _, v := range []string{d.Date, d.AvgPrice.String(), d.MaxPrice.String(), d.QtyArrived.String(), d.QtySold.String()} {
		b.WriteString(v + "|")
	}
	b.WriteString(itoa(d.Lots) + "|" + itoa(len(d.Sessions)))
	if d.MinPrice != nil {
		b.WriteString("|" + d.MinPrice.String())
	}
	return source.HashBytes([]byte(b.String()))
}

func sessionHash(x *source.Session) string {
	v := strings.Join([]string{x.Date, source.Key(x.Auctioneer), itoa(x.Lots), x.QtyArrived.String(), x.QtySold.String(), x.AvgPrice.String(), x.MaxPrice.String()}, "|")
	if x.MinPrice != nil {
		v += "|" + x.MinPrice.String()
	}
	return source.HashBytes([]byte(v))
}

func (s *Store) upsertByHash(ctx context.Context, selectQ string, selectArgs []any, hash string,
	insert func() error, update func(id int64) error) (string, error) {
	var id int64
	var current string
	err := s.db.QueryRowContext(ctx, selectQ, selectArgs...).Scan(&id, &current)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Inserted, insert()
	case err != nil:
		return "", err
	case current == hash:
		return Unchanged, nil
	default:
		return Updated, update(id)
	}
}

// UpsertDay stores a day benchmark idempotently. Updates bump the revision (source correction).
func (s *Store) UpsertDay(ctx context.Context, src string, d *source.Day, rawID int64) (string, error) {
	hash := dayHash(d)
	now := nowUTC()
	return s.upsertByHash(ctx,
		`SELECT id, content_hash FROM pulse_auction_daily WHERE source=? AND product_type='SMALL_CARDAMOM' AND auction_date=?`,
		[]any{src, d.Date}, hash,
		func() error {
			_, err := s.db.ExecContext(ctx,
				`INSERT INTO pulse_auction_daily (source, auction_date, avg_price, max_price, min_price, qty_arrived, qty_sold, lots,
				 session_count, content_hash, raw_response_id, first_seen_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
				 ON DUPLICATE KEY UPDATE content_hash=content_hash`,
				src, d.Date, d.AvgPrice.String(), d.MaxPrice.String(), nullDec(d.MinPrice), d.QtyArrived.String(), d.QtySold.String(),
				d.Lots, len(d.Sessions), hash, rawID, now, now)
			return err
		},
		func(id int64) error {
			_, err := s.db.ExecContext(ctx,
				`UPDATE pulse_auction_daily SET avg_price=?, max_price=?, min_price=COALESCE(?, min_price), qty_arrived=?, qty_sold=?, lots=?,
				 session_count=?, content_hash=?, raw_response_id=?, revision=revision+1, updated_at=? WHERE id=?`,
				d.AvgPrice.String(), d.MaxPrice.String(), nullDec(d.MinPrice), d.QtyArrived.String(), d.QtySold.String(), d.Lots,
				len(d.Sessions), hash, rawID, now, id)
			return err
		})
}

// UpsertSession stores one auctioneer session idempotently.
func (s *Store) UpsertSession(ctx context.Context, src string, x *source.Session, rawID int64) (string, error) {
	hash := sessionHash(x)
	now := nowUTC()
	key := source.Key(x.Auctioneer)
	outcome, err := s.upsertByHash(ctx,
		`SELECT id, content_hash FROM pulse_auction_sessions WHERE source=? AND auction_date=? AND auctioneer_key=?`,
		[]any{src, x.Date, key}, hash,
		func() error {
			_, err := s.db.ExecContext(ctx,
				`INSERT INTO pulse_auction_sessions (source, auction_date, auctioneer, auctioneer_key, source_record_id, lots, qty_arrived,
				 qty_sold, avg_price, max_price, min_price, source_created_at, source_updated_at, content_hash, raw_response_id,
				 first_seen_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				 ON DUPLICATE KEY UPDATE content_hash=content_hash`,
				src, x.Date, x.Auctioneer, key, nullStr(x.SourceRecordID), x.Lots, x.QtyArrived.String(), x.QtySold.String(),
				x.AvgPrice.String(), x.MaxPrice.String(), nullDec(x.MinPrice), nullTime(x.SourceCreatedAt), nullTime(x.SourceUpdatedAt),
				hash, rawID, now, now)
			return err
		},
		func(id int64) error {
			_, err := s.db.ExecContext(ctx,
				`UPDATE pulse_auction_sessions SET auctioneer=?, lots=?, qty_arrived=?, qty_sold=?, avg_price=?, max_price=?, min_price=?,
				 content_hash=?, raw_response_id=?, revision=revision+1, updated_at=? WHERE id=?`,
				x.Auctioneer, x.Lots, x.QtyArrived.String(), x.QtySold.String(), x.AvgPrice.String(), x.MaxPrice.String(),
				nullDec(x.MinPrice), hash, rawID, now, id)
			return err
		})
	if err != nil {
		return "", err
	}
	// Source metadata (ids, timestamps) may arrive later without changing values.
	if x.SourceRecordID != "" || x.SourceCreatedAt != nil {
		_, err = s.db.ExecContext(ctx,
			`UPDATE pulse_auction_sessions SET source_record_id=COALESCE(?, source_record_id),
			 source_created_at=COALESCE(?, source_created_at), source_updated_at=COALESCE(?, source_updated_at)
			 WHERE source=? AND auction_date=? AND auctioneer_key=?`,
			nullStr(x.SourceRecordID), nullTime(x.SourceCreatedAt), nullTime(x.SourceUpdatedAt), src, x.Date, key)
	}
	return outcome, err
}

// SetSessionValidation records cross-source validation for one session.
func (s *Store) SetSessionValidation(ctx context.Context, src, date, key, status, notes string, minPrice *decimal.Decimal) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE pulse_auction_sessions SET validation_status=?, validation_notes=?, min_price=COALESCE(min_price, ?)
		 WHERE source=? AND auction_date=? AND auctioneer_key=?`,
		status, nullStr(notes), nullDec(minPrice), src, date, key)
	return err
}

// SetDayValidation records cross-source validation for a day and fills the minimum when known.
func (s *Store) SetDayValidation(ctx context.Context, src, date, status, notes string, minPrice *decimal.Decimal) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE pulse_auction_daily SET validation_status=?, validation_notes=?, min_price=COALESCE(?, min_price)
		 WHERE source=? AND product_type='SMALL_CARDAMOM' AND auction_date=?`,
		status, nullStr(notes), nullDec(minPrice), src, date)
	return err
}

// SessionsForDate returns stored sessions of one source and date keyed by auctioneer key.
func (s *Store) SessionsForDate(ctx context.Context, src, date string) (map[string]Session, error) {
	items, _, err := s.ListSessions(ctx, Filter{Source: src, From: date, To: date, Page: 1, PageSize: 500})
	if err != nil {
		return nil, err
	}
	out := map[string]Session{}
	for _, it := range items {
		out[it.AuctioneerKey] = it
	}
	return out, nil
}

// ---- observations ----

// Observation tracks one source's publication of one auction date.
type Observation struct {
	Source                  string     `json:"source"`
	AuctionDate             string     `json:"auction_date"`
	Availability            string     `json:"availability"`
	FirstCheckedAt          time.Time  `json:"first_checked_at"`
	FirstAvailableAt        *time.Time `json:"first_available_at"`
	LastCheckedAt           time.Time  `json:"last_checked_at"`
	LastSuccessAt           *time.Time `json:"last_success_at"`
	LastModifiedAt          *time.Time `json:"last_modified_at"`
	SourcePublishedAt       *time.Time `json:"source_published_at"`
	SourceUpdatedAt         *time.Time `json:"source_updated_at"`
	PublicationDelayMinutes *int       `json:"publication_delay_minutes"`
	LastHTTPStatus          int        `json:"last_http_status"`
	CheckCount              int        `json:"check_count"`
	ChangeCount             int        `json:"change_count"`
	ContentHash             string     `json:"-"`
	LastError               *string    `json:"last_error"`
}

const obsCols = `source, auction_date, availability, first_checked_at, first_available_at, last_checked_at, last_success_at,
 last_modified_at, source_published_at, source_updated_at, publication_delay_minutes, last_http_status, check_count,
 change_count, content_hash, last_error`

func (s *Store) scanObs(sc interface{ Scan(...any) error }) (*Observation, error) {
	var o Observation
	var date time.Time
	var fa, ls, lm, sp, su sql.NullTime
	var delay sql.NullInt64
	var lastErr sql.NullString
	if err := sc.Scan(&o.Source, &date, &o.Availability, &o.FirstCheckedAt, &fa, &o.LastCheckedAt, &ls, &lm, &sp, &su, &delay,
		&o.LastHTTPStatus, &o.CheckCount, &o.ChangeCount, &o.ContentHash, &lastErr); err != nil {
		return nil, err
	}
	o.AuctionDate = date.Format(dateLayout)
	o.FirstCheckedAt = o.FirstCheckedAt.In(s.loc)
	o.LastCheckedAt = o.LastCheckedAt.In(s.loc)
	o.FirstAvailableAt, o.LastSuccessAt, o.LastModifiedAt = s.nt(fa), s.nt(ls), s.nt(lm)
	o.SourcePublishedAt, o.SourceUpdatedAt = s.nt(sp), s.nt(su)
	if delay.Valid {
		v := int(delay.Int64)
		o.PublicationDelayMinutes = &v
	}
	if lastErr.Valid {
		o.LastError = &lastErr.String
	}
	return &o, nil
}

func (s *Store) nt(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.In(s.loc)
	return &v
}

// GetObservation returns nil when the date was never checked.
func (s *Store) GetObservation(ctx context.Context, src, date string) (*Observation, error) {
	o, err := s.scanObs(s.db.QueryRowContext(ctx, `SELECT `+obsCols+` FROM pulse_source_observations WHERE source=? AND auction_date=?`, src, date))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return o, err
}

// SaveObservation upserts an observation.
func (s *Store) SaveObservation(ctx context.Context, o *Observation) error {
	var delay any
	if o.PublicationDelayMinutes != nil {
		delay = *o.PublicationDelayMinutes
	}
	var lastErr any
	if o.LastError != nil {
		lastErr = *o.LastError
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO pulse_source_observations (`+obsCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON DUPLICATE KEY UPDATE availability=VALUES(availability), first_available_at=VALUES(first_available_at),
		 last_checked_at=VALUES(last_checked_at), last_success_at=VALUES(last_success_at), last_modified_at=VALUES(last_modified_at),
		 source_published_at=VALUES(source_published_at), source_updated_at=VALUES(source_updated_at),
		 publication_delay_minutes=VALUES(publication_delay_minutes), last_http_status=VALUES(last_http_status),
		 check_count=VALUES(check_count), change_count=VALUES(change_count), content_hash=VALUES(content_hash), last_error=VALUES(last_error)`,
		o.Source, o.AuctionDate, o.Availability, o.FirstCheckedAt.UTC(), nullTime(o.FirstAvailableAt), o.LastCheckedAt.UTC(),
		nullTime(o.LastSuccessAt), nullTime(o.LastModifiedAt), nullTime(o.SourcePublishedAt), nullTime(o.SourceUpdatedAt), delay,
		o.LastHTTPStatus, o.CheckCount, o.ChangeCount, o.ContentHash, lastErr)
	return err
}

// ---- grades ----

// Mapping is a migration-controlled external→Control grade mapping.
type Mapping struct {
	ID               int64  `json:"id"`
	Source           string `json:"source"`
	ExternalGrade    string `json:"external_grade"`
	ExternalSize     string `json:"external_size"`
	ControlProductID string `json:"control_product_id"`
	ControlGradeID   string `json:"control_grade_id"`
	Active           bool   `json:"active"`
	Notes            string `json:"notes"`
}

func (s *Store) ListMappings(ctx context.Context) ([]Mapping, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source, external_grade, external_size, control_product_id, control_grade_id, active, COALESCE(notes,'')
		 FROM pulse_grade_mappings ORDER BY external_grade, external_size, source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mapping
	for rows.Next() {
		var m Mapping
		if err := rows.Scan(&m.ID, &m.Source, &m.ExternalGrade, &m.ExternalSize, &m.ControlProductID, &m.ControlGradeID, &m.Active, &m.Notes); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func gradeHash(g *source.GradePrice) string {
	v := strings.Join([]string{g.Date, source.Key(g.Auctioneer), source.Key(g.ExternalGrade), source.Key(g.ExternalSize),
		g.QtySold.String(), g.Price.String(), itoa(g.Lots)}, "|")
	if g.MinPrice != nil {
		v += "|min" + g.MinPrice.String()
	}
	if g.MaxPrice != nil {
		v += "|max" + g.MaxPrice.String()
	}
	return source.HashBytes([]byte(v))
}

// UpsertGradePrice stores genuine grade-level data and its current mapping. It returns the outcome
// and the previous mapping status ("" when new).
func (s *Store) UpsertGradePrice(ctx context.Context, src string, g *source.GradePrice, m Resolution, rawID int64) (string, string, error) {
	hash := gradeHash(g)
	now := nowUTC()
	akey := source.Key(g.Auctioneer)
	var id int64
	var current, prevStatus string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, content_hash, mapping_status FROM pulse_grade_prices
		 WHERE source=? AND auction_date=? AND auctioneer_key=? AND external_grade=? AND external_size=?`,
		src, g.Date, akey, g.ExternalGrade, g.ExternalSize).Scan(&id, &current, &prevStatus)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO pulse_grade_prices (source, auction_date, auctioneer, auctioneer_key, external_grade, external_size, quantity_sold,
			 price, min_price, max_price, lots, mapping_status, mapping_note, control_product_id, control_grade_id, content_hash,
			 raw_response_id, first_seen_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			src, g.Date, g.Auctioneer, akey, g.ExternalGrade, g.ExternalSize, g.QtySold.String(), g.Price.String(),
			nullDec(g.MinPrice), nullDec(g.MaxPrice), g.Lots, m.Status, nullStr(m.Note), nullStr(m.ProductID), nullStr(m.GradeID),
			hash, rawID, now, now)
		return Inserted, "", err
	case err != nil:
		return "", "", err
	}
	outcome := Unchanged
	if current != hash {
		outcome = Updated
		_, err = s.db.ExecContext(ctx,
			`UPDATE pulse_grade_prices SET quantity_sold=?, price=?, min_price=?, max_price=?, lots=?, content_hash=?, raw_response_id=?,
			 revision=revision+1, updated_at=? WHERE id=?`,
			g.QtySold.String(), g.Price.String(), nullDec(g.MinPrice), nullDec(g.MaxPrice), g.Lots, hash, rawID, now, id)
		if err != nil {
			return "", "", err
		}
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE pulse_grade_prices SET mapping_status=?, mapping_note=?, control_product_id=?, control_grade_id=? WHERE id=?`,
		m.Status, nullStr(m.Note), nullStr(m.ProductID), nullStr(m.GradeID), id)
	return outcome, prevStatus, err
}

// WithdrawGradeRows marks rows of (source, date) whose content is no longer in the source.
func (s *Store) WithdrawGradeRows(ctx context.Context, src, date string, keep []string) (int64, error) {
	q := `UPDATE pulse_grade_prices SET mapping_status='withdrawn', updated_at=? WHERE source=? AND auction_date=?
	 AND mapping_status <> 'withdrawn'`
	args := []any{nowUTC(), src, date}
	if len(keep) > 0 {
		q += ` AND content_hash NOT IN (?` + strings.Repeat(",?", len(keep)-1) + `)`
		for _, h := range keep {
			args = append(args, h)
		}
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// GradeRow is a mapped grade-level row used for weighted averages.
type GradeRow struct {
	Date      string
	ProductID string
	GradeID   string
	Qty       decimal.Decimal
	Price     decimal.Decimal
}

// MappedGradeRows returns mapped grade rows for the given dates.
func (s *Store) MappedGradeRows(ctx context.Context, from, to string) ([]GradeRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT auction_date, control_product_id, control_grade_id, quantity_sold, price FROM pulse_grade_prices
		 WHERE mapping_status='mapped' AND auction_date BETWEEN ? AND ? ORDER BY auction_date, control_grade_id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GradeRow
	for rows.Next() {
		var r GradeRow
		var d time.Time
		var q, p string
		if err := rows.Scan(&d, &r.ProductID, &r.GradeID, &q, &p); err != nil {
			return nil, err
		}
		r.Date = d.Format(dateLayout)
		r.Qty, _ = decimal.NewFromString(q)
		r.Price, _ = decimal.NewFromString(p)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- publishing ----

// LastPublishedPrice returns the price of the last accepted publish for a grade/date.
func (s *Store) LastPublishedPrice(ctx context.Context, date, gradeID string) (decimal.Decimal, bool, error) {
	var p string
	err := s.db.QueryRowContext(ctx,
		`SELECT price FROM pulse_publish_history WHERE auction_date=? AND control_grade_id=? AND status IN ('inserted','updated','unchanged')
		 ORDER BY id DESC LIMIT 1`, date, gradeID).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return decimal.Zero, false, nil
	}
	if err != nil {
		return decimal.Zero, false, err
	}
	d, err := decimal.NewFromString(p)
	return d, err == nil, err
}

// PublishRecord is one row of pulse_publish_history.
type PublishRecord struct {
	ID               int64     `json:"id"`
	AuctionDate      string    `json:"auction_date"`
	ControlProductID string    `json:"control_product_id"`
	ControlGradeID   string    `json:"control_grade_id"`
	Price            string    `json:"price"`
	PublishedPrice   string    `json:"published_price"`
	QuantitySold     string    `json:"quantity_sold"`
	SourceRows       int       `json:"source_rows"`
	Status           string    `json:"status"`
	Error            *string   `json:"error"`
	SyncRunID        *int64    `json:"sync_run_id"`
	PublishedAt      time.Time `json:"published_at"`
}

func (s *Store) InsertPublish(ctx context.Context, r *PublishRecord) error {
	var errText, run any
	if r.Error != nil {
		errText = *r.Error
	}
	if r.SyncRunID != nil {
		run = *r.SyncRunID
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO pulse_publish_history (auction_date, control_product_id, control_grade_id, price, published_price, quantity_sold,
		 source_rows, status, error, sync_run_id, published_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		r.AuctionDate, r.ControlProductID, r.ControlGradeID, r.Price, r.PublishedPrice, r.QuantitySold, r.SourceRows, r.Status,
		errText, run, nowUTC())
	return err
}

// ---- events ----

// Event is one SSE / log event.
type Event struct {
	ID        int64          `json:"id"`
	Type      string         `json:"type"`
	Level     string         `json:"level"`
	Payload   map[string]any `json:"payload"`
	CreatedAt time.Time      `json:"created_at"`
}

func itoa(i int) string {
	return decimal.NewFromInt(int64(i)).String()
}

const dateLayout = "2006-01-02"
