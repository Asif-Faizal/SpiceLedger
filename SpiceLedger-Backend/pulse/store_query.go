package pulse

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Filter holds read API filters and pagination.
type Filter struct {
	From, To   string
	Source     string
	Auctioneer string
	Product    string
	Grade      string
	Status     string
	Type       string
	Level      string
	Page       int
	PageSize   int
}

func (f Filter) offset() int { return (f.Page - 1) * f.PageSize }

type where struct {
	parts []string
	args  []any
}

func (w *where) add(cond string, args ...any) {
	w.parts = append(w.parts, cond)
	w.args = append(w.args, args...)
}

func (w *where) sql() string {
	if len(w.parts) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.parts, " AND ")
}

func (w *where) dates(col string, f Filter) {
	if f.From != "" {
		w.add(col+" >= ?", f.From)
	}
	if f.To != "" {
		w.add(col+" <= ?", f.To)
	}
}

func like(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// decStr normalises a DECIMAL column to a canonical string ("2547.2800" → "2547.28").
func decStr(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return s
	}
	return d.String()
}

func decPtr(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	v := decStr(s.String)
	return &v
}

func (s *Store) count(ctx context.Context, table string, w *where) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+w.sql(), w.args...).Scan(&n)
	return n, err
}

// DailyPrice is a day benchmark row.
type DailyPrice struct {
	Source           string    `json:"source"`
	AuctionDate      string    `json:"auction_date"`
	AvgPrice         string    `json:"avg_price"`
	MaxPrice         string    `json:"max_price"`
	MinPrice         *string   `json:"min_price"`
	QtyArrived       string    `json:"qty_arrived"`
	QtySold          string    `json:"qty_sold"`
	Lots             int       `json:"lots"`
	SessionCount     int       `json:"session_count"`
	ValidationStatus string    `json:"validation_status"`
	ValidationNotes  *string   `json:"validation_notes"`
	Revision         int       `json:"revision"`
	RawResponseID    *int64    `json:"raw_response_id"`
	FirstSeenAt      time.Time `json:"first_seen_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (s *Store) ListDaily(ctx context.Context, f Filter, asc bool) ([]DailyPrice, int, error) {
	w := &where{}
	w.dates("auction_date", f)
	if f.Source != "" {
		w.add("source = ?", f.Source)
	}
	total, err := s.count(ctx, "pulse_auction_daily", w)
	if err != nil {
		return nil, 0, err
	}
	order := "DESC"
	if asc {
		order = "ASC"
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT source, auction_date, avg_price, max_price, min_price, qty_arrived, qty_sold, lots, session_count, validation_status,
		 validation_notes, revision, raw_response_id, first_seen_at, updated_at FROM pulse_auction_daily`+w.sql()+
			` ORDER BY auction_date `+order+`, source LIMIT ? OFFSET ?`, append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []DailyPrice{}
	for rows.Next() {
		var d DailyPrice
		var date time.Time
		var minP, notes sql.NullString
		var raw sql.NullInt64
		if err := rows.Scan(&d.Source, &date, &d.AvgPrice, &d.MaxPrice, &minP, &d.QtyArrived, &d.QtySold, &d.Lots, &d.SessionCount,
			&d.ValidationStatus, &notes, &d.Revision, &raw, &d.FirstSeenAt, &d.UpdatedAt); err != nil {
			return nil, 0, err
		}
		d.AuctionDate = date.Format(dateLayout)
		d.AvgPrice, d.MaxPrice, d.QtyArrived, d.QtySold = decStr(d.AvgPrice), decStr(d.MaxPrice), decStr(d.QtyArrived), decStr(d.QtySold)
		d.MinPrice = decPtr(minP)
		if notes.Valid {
			d.ValidationNotes = &notes.String
		}
		if raw.Valid {
			d.RawResponseID = &raw.Int64
		}
		d.FirstSeenAt, d.UpdatedAt = d.FirstSeenAt.In(s.loc), d.UpdatedAt.In(s.loc)
		out = append(out, d)
	}
	return out, total, rows.Err()
}

// Session is an auctioneer session row.
type Session struct {
	ID               int64      `json:"id"`
	Source           string     `json:"source"`
	AuctionDate      string     `json:"auction_date"`
	Auctioneer       string     `json:"auctioneer"`
	AuctioneerKey    string     `json:"-"`
	SourceRecordID   *string    `json:"source_record_id"`
	Lots             int        `json:"lots"`
	QtyArrived       string     `json:"qty_arrived"`
	QtySold          string     `json:"qty_sold"`
	AvgPrice         string     `json:"avg_price"`
	MaxPrice         string     `json:"max_price"`
	MinPrice         *string    `json:"min_price"`
	SourceCreatedAt  *time.Time `json:"source_created_at"`
	SourceUpdatedAt  *time.Time `json:"source_updated_at"`
	ValidationStatus string     `json:"validation_status"`
	ValidationNotes  *string    `json:"validation_notes"`
	Revision         int        `json:"revision"`
	RawResponseID    *int64     `json:"raw_response_id"`
	FirstSeenAt      time.Time  `json:"first_seen_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (s *Store) ListSessions(ctx context.Context, f Filter) ([]Session, int, error) {
	w := &where{}
	w.dates("auction_date", f)
	if f.Source != "" {
		w.add("source = ?", f.Source)
	}
	if f.Auctioneer != "" {
		w.add("auctioneer LIKE ?", like(f.Auctioneer))
	}
	total, err := s.count(ctx, "pulse_auction_sessions", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source, auction_date, auctioneer, auctioneer_key, source_record_id, lots, qty_arrived, qty_sold, avg_price, max_price,
		 min_price, source_created_at, source_updated_at, validation_status, validation_notes, revision, raw_response_id, first_seen_at,
		 updated_at FROM pulse_auction_sessions`+w.sql()+` ORDER BY auction_date DESC, auctioneer, source LIMIT ? OFFSET ?`,
		append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var x Session
		var date time.Time
		var rec, minP, notes sql.NullString
		var sc, su sql.NullTime
		var raw sql.NullInt64
		if err := rows.Scan(&x.ID, &x.Source, &date, &x.Auctioneer, &x.AuctioneerKey, &rec, &x.Lots, &x.QtyArrived, &x.QtySold, &x.AvgPrice,
			&x.MaxPrice, &minP, &sc, &su, &x.ValidationStatus, &notes, &x.Revision, &raw, &x.FirstSeenAt, &x.UpdatedAt); err != nil {
			return nil, 0, err
		}
		x.AuctionDate = date.Format(dateLayout)
		x.QtyArrived, x.QtySold, x.AvgPrice, x.MaxPrice = decStr(x.QtyArrived), decStr(x.QtySold), decStr(x.AvgPrice), decStr(x.MaxPrice)
		x.MinPrice = decPtr(minP)
		if rec.Valid {
			x.SourceRecordID = &rec.String
		}
		if notes.Valid {
			x.ValidationNotes = &notes.String
		}
		if raw.Valid {
			x.RawResponseID = &raw.Int64
		}
		x.SourceCreatedAt, x.SourceUpdatedAt = s.nt(sc), s.nt(su)
		x.FirstSeenAt, x.UpdatedAt = x.FirstSeenAt.In(s.loc), x.UpdatedAt.In(s.loc)
		out = append(out, x)
	}
	return out, total, rows.Err()
}

// GradePriceRow is a grade-level price row.
type GradePriceRow struct {
	ID               int64     `json:"id"`
	Source           string    `json:"source"`
	AuctionDate      string    `json:"auction_date"`
	Auctioneer       string    `json:"auctioneer"`
	ExternalGrade    string    `json:"external_grade"`
	ExternalSize     string    `json:"external_size"`
	QuantitySold     string    `json:"quantity_sold"`
	Price            string    `json:"price"`
	MinPrice         *string   `json:"min_price"`
	MaxPrice         *string   `json:"max_price"`
	Lots             int       `json:"lots"`
	MappingStatus    string    `json:"mapping_status"`
	MappingNote      *string   `json:"mapping_note"`
	ControlProductID *string   `json:"control_product_id"`
	ControlGradeID   *string   `json:"control_grade_id"`
	Revision         int       `json:"revision"`
	RawResponseID    *int64    `json:"raw_response_id"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (s *Store) ListGradePrices(ctx context.Context, f Filter) ([]GradePriceRow, int, error) {
	w := &where{}
	w.dates("auction_date", f)
	if f.Source != "" {
		w.add("source = ?", f.Source)
	}
	if f.Auctioneer != "" {
		w.add("auctioneer LIKE ?", like(f.Auctioneer))
	}
	if f.Product != "" {
		w.add("control_product_id = ?", f.Product)
	}
	if f.Grade != "" {
		w.add("(control_grade_id = ? OR external_grade LIKE ?)", f.Grade, like(f.Grade))
	}
	if f.Status != "" {
		w.add("mapping_status = ?", f.Status)
	}
	total, err := s.count(ctx, "pulse_grade_prices", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, source, auction_date, auctioneer, external_grade, external_size, quantity_sold, price, min_price, max_price, lots,
		 mapping_status, mapping_note, control_product_id, control_grade_id, revision, raw_response_id, updated_at
		 FROM pulse_grade_prices`+w.sql()+` ORDER BY auction_date DESC, external_grade, external_size LIMIT ? OFFSET ?`,
		append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []GradePriceRow{}
	for rows.Next() {
		var g GradePriceRow
		var date time.Time
		var minP, maxP, note, pid, gid sql.NullString
		var raw sql.NullInt64
		if err := rows.Scan(&g.ID, &g.Source, &date, &g.Auctioneer, &g.ExternalGrade, &g.ExternalSize, &g.QuantitySold, &g.Price, &minP,
			&maxP, &g.Lots, &g.MappingStatus, &note, &pid, &gid, &g.Revision, &raw, &g.UpdatedAt); err != nil {
			return nil, 0, err
		}
		g.AuctionDate = date.Format(dateLayout)
		g.QuantitySold, g.Price = decStr(g.QuantitySold), decStr(g.Price)
		g.MinPrice, g.MaxPrice = decPtr(minP), decPtr(maxP)
		for _, p := range []struct {
			src sql.NullString
			dst **string
		}{{note, &g.MappingNote}, {pid, &g.ControlProductID}, {gid, &g.ControlGradeID}} {
			if p.src.Valid {
				v := p.src.String
				*p.dst = &v
			}
		}
		if raw.Valid {
			g.RawResponseID = &raw.Int64
		}
		g.UpdatedAt = g.UpdatedAt.In(s.loc)
		out = append(out, g)
	}
	return out, total, rows.Err()
}

// SyncRun is a sync run row.
type SyncRun struct {
	ID               int64      `json:"id"`
	Trigger          string     `json:"trigger"`
	Status           string     `json:"status"`
	FromDate         string     `json:"from_date"`
	ToDate           string     `json:"to_date"`
	StartedAt        time.Time  `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at"`
	RecordsFetched   int        `json:"records_fetched"`
	RecordsInserted  int        `json:"records_inserted"`
	RecordsUpdated   int        `json:"records_updated"`
	RecordsUnchanged int        `json:"records_unchanged"`
	PricesPublished  int        `json:"prices_published"`
	ErrorCount       int        `json:"error_count"`
	PendingDates     []string   `json:"pending_dates"`
	Error            *string    `json:"error"`
}

func (s *Store) ListRuns(ctx context.Context, f Filter) ([]SyncRun, int, error) {
	w := &where{}
	if f.From != "" {
		w.add("started_at >= ?", f.From)
	}
	if f.To != "" {
		w.add("started_at < DATE_ADD(?, INTERVAL 1 DAY)", f.To)
	}
	if f.Status != "" {
		w.add("status = ?", f.Status)
	}
	if f.Type != "" {
		w.add("trigger_type = ?", f.Type)
	}
	total, err := s.count(ctx, "pulse_sync_runs", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, trigger_type, status, from_date, to_date, started_at, finished_at, records_fetched, records_inserted, records_updated,
		 records_unchanged, prices_published, error_count, pending_dates, error FROM pulse_sync_runs`+w.sql()+
			` ORDER BY id DESC LIMIT ? OFFSET ?`, append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []SyncRun{}
	for rows.Next() {
		var r SyncRun
		var fd, td time.Time
		var fin sql.NullTime
		var pending string
		var errText sql.NullString
		if err := rows.Scan(&r.ID, &r.Trigger, &r.Status, &fd, &td, &r.StartedAt, &fin, &r.RecordsFetched, &r.RecordsInserted,
			&r.RecordsUpdated, &r.RecordsUnchanged, &r.PricesPublished, &r.ErrorCount, &pending, &errText); err != nil {
			return nil, 0, err
		}
		r.FromDate, r.ToDate = fd.Format(dateLayout), td.Format(dateLayout)
		r.StartedAt = r.StartedAt.In(s.loc)
		r.FinishedAt = s.nt(fin)
		r.PendingDates = []string{}
		if pending != "" {
			r.PendingDates = strings.Split(pending, ",")
		}
		if errText.Valid {
			r.Error = &errText.String
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// LastRun returns the most recent run with the status ("" for any), or nil.
func (s *Store) LastRun(ctx context.Context, status string) (*SyncRun, error) {
	runs, _, err := s.ListRuns(ctx, Filter{Page: 1, PageSize: 1, Status: status})
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[0], nil
}

func (s *Store) ListObservations(ctx context.Context, f Filter) ([]Observation, int, error) {
	w := &where{}
	w.dates("auction_date", f)
	if f.Source != "" {
		w.add("source = ?", f.Source)
	}
	if f.Status != "" {
		w.add("availability = ?", f.Status)
	}
	total, err := s.count(ctx, "pulse_source_observations", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+obsCols+` FROM pulse_source_observations`+w.sql()+
		` ORDER BY auction_date DESC, source LIMIT ? OFFSET ?`, append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Observation{}
	for rows.Next() {
		o, err := s.scanObs(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *o)
	}
	return out, total, rows.Err()
}

func (s *Store) ListPublish(ctx context.Context, f Filter) ([]PublishRecord, int, error) {
	w := &where{}
	w.dates("auction_date", f)
	if f.Product != "" {
		w.add("control_product_id = ?", f.Product)
	}
	if f.Grade != "" {
		w.add("control_grade_id = ?", f.Grade)
	}
	if f.Status != "" {
		w.add("status = ?", f.Status)
	}
	total, err := s.count(ctx, "pulse_publish_history", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, auction_date, control_product_id, control_grade_id, price, published_price, quantity_sold, source_rows, status, error,
		 sync_run_id, published_at FROM pulse_publish_history`+w.sql()+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []PublishRecord{}
	for rows.Next() {
		var r PublishRecord
		var date time.Time
		var errText sql.NullString
		var run sql.NullInt64
		if err := rows.Scan(&r.ID, &date, &r.ControlProductID, &r.ControlGradeID, &r.Price, &r.PublishedPrice, &r.QuantitySold, &r.SourceRows,
			&r.Status, &errText, &run, &r.PublishedAt); err != nil {
			return nil, 0, err
		}
		r.AuctionDate = date.Format(dateLayout)
		r.Price, r.QuantitySold = decStr(r.Price), decStr(r.QuantitySold)
		if errText.Valid {
			r.Error = &errText.String
		}
		if run.Valid {
			r.SyncRunID = &run.Int64
		}
		r.PublishedAt = r.PublishedAt.In(s.loc)
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// RawMeta describes a stored raw response (body only via GetRaw).
type RawMeta struct {
	ID         int64     `json:"id"`
	Source     string    `json:"source"`
	Endpoint   string    `json:"endpoint"`
	HTTPStatus int       `json:"http_status"`
	BodySHA256 string    `json:"body_sha256"`
	BodyBytes  int       `json:"body_bytes"`
	Error      *string   `json:"error"`
	SyncRunID  *int64    `json:"sync_run_id"`
	FetchedAt  time.Time `json:"fetched_at"`
	Body       *string   `json:"body,omitempty"`
}

const rawCols = `id, source, endpoint, http_status, body_sha256, COALESCE(LENGTH(body),0), error, sync_run_id, fetched_at`

func (s *Store) scanRaw(sc interface{ Scan(...any) error }, extra ...any) (*RawMeta, error) {
	var r RawMeta
	var errText sql.NullString
	var run sql.NullInt64
	dst := append([]any{&r.ID, &r.Source, &r.Endpoint, &r.HTTPStatus, &r.BodySHA256, &r.BodyBytes, &errText, &run, &r.FetchedAt}, extra...)
	if err := sc.Scan(dst...); err != nil {
		return nil, err
	}
	if errText.Valid {
		r.Error = &errText.String
	}
	if run.Valid {
		r.SyncRunID = &run.Int64
	}
	r.FetchedAt = r.FetchedAt.In(s.loc)
	return &r, nil
}

func (s *Store) ListRaw(ctx context.Context, f Filter) ([]RawMeta, int, error) {
	w := &where{}
	if f.Source != "" {
		w.add("source LIKE ?", like(f.Source))
	}
	if f.From != "" {
		w.add("fetched_at >= ?", f.From)
	}
	if f.To != "" {
		w.add("fetched_at < DATE_ADD(?, INTERVAL 1 DAY)", f.To)
	}
	if f.Status == "error" {
		w.add("(error IS NOT NULL OR http_status >= 400 OR http_status = 0)")
	}
	total, err := s.count(ctx, "pulse_raw_responses", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+rawCols+` FROM pulse_raw_responses`+w.sql()+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []RawMeta{}
	for rows.Next() {
		r, err := s.scanRaw(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *r)
	}
	return out, total, rows.Err()
}

// GetRaw returns one raw response with its body, or nil.
func (s *Store) GetRaw(ctx context.Context, id int64) (*RawMeta, error) {
	var body sql.NullString
	r, err := s.scanRaw(s.db.QueryRowContext(ctx, `SELECT `+rawCols+`, body FROM pulse_raw_responses WHERE id=?`, id), &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if body.Valid {
		r.Body = &body.String
	}
	return r, nil
}

// ---- events ----

func (s *Store) InsertEvent(ctx context.Context, e *Event) error {
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO pulse_events (event_type, level, payload, created_at) VALUES (?,?,?,?)`,
		e.Type, e.Level, string(payload), e.CreatedAt.UTC())
	if err != nil {
		return err
	}
	e.ID, err = res.LastInsertId()
	return err
}

func (s *Store) scanEvents(rows *sql.Rows) ([]Event, error) {
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var payload string
		if err := rows.Scan(&e.ID, &e.Type, &e.Level, &payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(payload), &e.Payload)
		e.CreatedAt = e.CreatedAt.In(s.loc)
		out = append(out, e)
	}
	return out, rows.Err()
}

// EventsAfter returns events with id > after, oldest first.
func (s *Store) EventsAfter(ctx context.Context, after int64, limit int) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, event_type, level, payload, created_at FROM pulse_events WHERE id > ? ORDER BY id ASC LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	return s.scanEvents(rows)
}

// LatestEventID returns the newest event id (0 if none).
func (s *Store) LatestEventID(ctx context.Context) (int64, error) {
	var id sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT MAX(id) FROM pulse_events`).Scan(&id)
	return id.Int64, err
}

// ListEvents lists events newest first (Logs page).
func (s *Store) ListEvents(ctx context.Context, f Filter) ([]Event, int, error) {
	w := &where{}
	if f.Type != "" {
		w.add("event_type LIKE ?", strings.ReplaceAll(like(f.Type), "*", "%"))
	}
	if f.Level != "" {
		w.add("level = ?", f.Level)
	}
	if f.From != "" {
		w.add("created_at >= ?", f.From)
	}
	if f.To != "" {
		w.add("created_at < DATE_ADD(?, INTERVAL 1 DAY)", f.To)
	}
	total, err := s.count(ctx, "pulse_events", w)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, event_type, level, payload, created_at FROM pulse_events`+w.sql()+
		` ORDER BY id DESC LIMIT ? OFFSET ?`, append(w.args, f.PageSize, f.offset())...)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.scanEvents(rows)
	return out, total, err
}

// PruneEvents deletes events older than before.
func (s *Store) PruneEvents(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pulse_events WHERE created_at < ? LIMIT 10000`, before.UTC())
	return err
}
