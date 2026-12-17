package pulse

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"

	"github.com/Asif-Faizal/SpiceLedger-Backend/control"
	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
	"github.com/Asif-Faizal/SpiceLedger-Backend/pulse/source"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

// ---- test database (same convention as market integration tests) ----

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	name := getenv("PULSE_TEST_DB_NAME", "spice_ledger_pulse_test")
	if !strings.HasSuffix(name, "_test") {
		t.Fatal("refusing to reset a database whose name does not end in _test")
	}
	base := fmt.Sprintf("%s:%s@tcp(%s:%s)/", getenv("SPICE_TEST_DB_USER", "root"), getenv("SPICE_TEST_DB_PASSWORD", "1234"),
		getenv("SPICE_TEST_DB_HOST", "127.0.0.1"), getenv("SPICE_TEST_DB_PORT", "3306"))
	server, err := sql.Open("mysql", base+"?parseTime=true")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.PingContext(ctx); err != nil {
		server.Close()
		t.Skipf("mysql not available: %v", err)
	}
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name, "CREATE DATABASE " + name} {
		if _, err := server.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	server.Close()
	db, err := sql.Open("mysql", base+name+"?parseTime=true&multiStatements=true")
	if err != nil {
		t.Fatal(err)
	}
	goose.SetTableName("goose_migrations")
	_ = goose.SetDialect("mysql")
	goose.SetLogger(goose.NopLogger())
	_, file, _, _ := runtime.Caller(0)
	if err := goose.Up(db, filepath.Join(filepath.Dir(file), "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// ---- fake sources ----

type fakeSources struct {
	mu        sync.Mutex
	days      []map[string]any // spicesinfo daily days
	down      bool
	boardHTML []byte
}

func newFakeSources(t *testing.T) (*fakeSources, *httptest.Server) {
	raw, err := os.ReadFile("source/testdata/spicesinfo_daily.json")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Days []map[string]any `json:"days"`
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		t.Fatal(err)
	}
	board, _ := os.ReadFile("source/testdata/spicesboard_page1.html")
	fs := &fakeSources{days: payload.Days, boardHTML: board}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		if fs.down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		switch {
		case r.URL.Path == "/auction-history/daily":
			from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
			out := []map[string]any{}
			for _, d := range fs.days {
				if s := d["date"].(string); s >= from && s <= to {
					out = append(out, d)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"from": from, "to": to, "days": out})
		case strings.HasPrefix(r.URL.Path, "/auction-all/"):
			_, _ = w.Write([]byte("[]"))
		case r.URL.Path == "/board" && r.URL.RawQuery == "":
			_, _ = w.Write(fs.boardHTML)
		default:
			_, _ = w.Write([]byte("<table></table>"))
		}
	}))
	t.Cleanup(srv.Close)
	return fs, srv
}

func (fs *fakeSources) set(fn func()) { fs.mu.Lock(); defer fs.mu.Unlock(); fn() }

// ---- fake Control: validates like Control's UpsertDailyPrices ----

type fakeControl struct {
	mu       sync.Mutex
	products []ControlProduct
	grades   []ControlGrade
	prices   map[string]string // date|grade → price
	calls    int
	fail     bool
}

func (c *fakeControl) ListProducts(ctx context.Context) ([]ControlProduct, error) {
	return c.products, nil
}
func (c *fakeControl) ListGrades(ctx context.Context, productID string) ([]ControlGrade, error) {
	var out []ControlGrade
	for _, g := range c.grades {
		if g.ProductID == productID {
			out = append(out, g)
		}
	}
	return out, nil
}
func (c *fakeControl) UpsertDailyPrices(ctx context.Context, items []*pb.DailyPriceUpsert) ([]*pb.DailyPriceUpsertResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.fail {
		return nil, fmt.Errorf("control unavailable")
	}
	var out []*pb.DailyPriceUpsertResult
	for _, it := range items {
		res := &pb.DailyPriceUpsertResult{ProductId: it.ProductId, GradeId: it.GradeId, Date: it.Date}
		in, err := control.ValidatePriceUpsert(it)
		if err != nil {
			res.Status, res.Error = control.UpsertRejected, err.Error()
			out = append(out, res)
			continue
		}
		k := it.Date + "|" + it.GradeId
		price := in.Price.StringFixed(2)
		switch prev, ok := c.prices[k]; {
		case !ok:
			res.Status = control.UpsertInserted
		case prev == price:
			res.Status = control.UpsertUnchanged
		default:
			res.Status = control.UpsertUpdated
		}
		c.prices[k] = price
		res.Price = price
		out = append(out, res)
	}
	return out, nil
}

// ---- harness ----

type harness struct {
	t      *testing.T
	db     *sql.DB
	store  *Store
	syncer *Syncer
	ctrl   *fakeControl
	fs     *fakeSources
	csvDir string
	now    time.Time
	api    *API
}

func newHarness(t *testing.T) *harness {
	db := openTestDB(t)
	loc, _ := time.LoadLocation("Asia/Kolkata")
	fs, srv := newFakeSources(t)
	logger := util.NewLogger("error")
	store := NewStore(db, loc)
	cfg := &Config{Loc: loc, Timezone: "Asia/Kolkata", BackfillDays: 7, AutoPublish: true, ControlProductName: "Cardamom",
		MorningSync: "40 13 * * *", AfternoonSync: "25 18 * * *", RetrySync: "*/20 19-22 * * *", ReconciliationSync: "0 7 * * *",
		ReconcileDays: 2, SSEHeartbeat: 50 * time.Millisecond, Base: &util.Config{PulseInternalToken: "internal-secret"}}
	h := &harness{t: t, db: db, store: store, fs: fs, csvDir: t.TempDir(),
		now: time.Date(2026, 12, 17, 10, 0, 0, 0, loc),
		ctrl: &fakeControl{prices: map[string]string{},
			products: []ControlProduct{{ID: "prd_pepper", Name: "Black Pepper", Status: "active"}, {ID: "prd_card", Name: "Cardamom", Status: "active"}},
			grades: []ControlGrade{{ID: "grd_8mm", ProductID: "prd_card", Name: "8mm Bold", Status: "active"},
				{ID: "grd_7mm", ProductID: "prd_card", Name: "7mm", Status: "active"}}}}
	client := source.NewHTTPClient(2*time.Second, 0)
	h.syncer = &Syncer{Store: store, Hub: NewHub(store, logger, 64), Cfg: cfg, Logger: logger, Control: h.ctrl,
		Primary:      source.NewSpicesinfo(srv.URL, client, nil),
		Validators:   []source.AuctionSource{&source.SpicesBoard{URL: srv.URL + "/board", HTTP: client, MaxPages: 2}},
		GradeSources: []source.GradeSource{&source.CSVGradeFeed{Dir: h.csvDir}},
		Now:          func() time.Time { return h.now }}
	sched, err := NewScheduler(context.Background(), h.syncer, cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.api = &API{Store: store, Syncer: h.syncer, Scheduler: sched, Hub: h.syncer.Hub, Cfg: cfg, Logger: logger, Started: h.now}
	return h
}

func (h *harness) run(trigger, from, to string) *RunStats {
	h.t.Helper()
	f, _ := time.ParseInLocation(dateLayout, from, h.syncer.Cfg.Loc)
	tt, _ := time.ParseInLocation(dateLayout, to, h.syncer.Cfg.Loc)
	r, err := h.syncer.Run(context.Background(), trigger, f, tt)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *harness) scalar(q string, args ...any) string {
	h.t.Helper()
	var v sql.NullString
	if err := h.db.QueryRow(q, args...).Scan(&v); err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
	return v.String
}

func (h *harness) writeCSV(name, body string) {
	if err := os.WriteFile(filepath.Join(h.csvDir, name), []byte(body), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// ---- tests ----

func TestSevenDayBackfillIdempotentAndValidated(t *testing.T) {
	h := newHarness(t)
	sched := h.api.Scheduler
	if err := sched.Backfill(); err != nil {
		t.Fatal(err)
	}
	if got := h.scalar(`SELECT CONCAT(from_date,'..',to_date,' ',trigger_type,' ',status) FROM pulse_sync_runs ORDER BY id LIMIT 1`); got != "2026-12-10..2026-12-16 startup_backfill success" {
		t.Fatalf("backfill window: %s", got)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM pulse_auction_daily WHERE source='spicesinfo'`); n != "6" {
		t.Fatalf("daily rows %s", n)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM pulse_auction_sessions WHERE source='spicesinfo'`); n != "12" {
		t.Fatalf("session rows %s", n)
	}
	if a := h.scalar(`SELECT availability FROM pulse_source_observations WHERE source='spicesinfo' AND auction_date='2026-12-13'`); a != AvailNoAuction {
		t.Fatalf("2026-12-13 (no auction) = %s", a)
	}
	// Spices Board validates the sessions and supplies the minimum price.
	if v := h.scalar(`SELECT CONCAT(validation_status,' ',min_price) FROM pulse_auction_daily WHERE source='spicesinfo' AND auction_date='2026-12-16'`); v != "validated 2056.0000" {
		t.Fatalf("validation: %s", v)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_auction_sessions WHERE source='spicesinfo' AND validation_status='validated'`); v != "10" {
		t.Fatalf("validated sessions %s", v)
	}
	// Raw responses kept and linked.
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_auction_daily d JOIN pulse_raw_responses r ON r.id=d.raw_response_id`); v == "0" {
		t.Fatal("daily rows not linked to raw responses")
	}
	// No grade data → Control never called; benchmarks stay in Pulse.
	if h.ctrl.calls != 0 {
		t.Fatalf("control called %d times without grade data", h.ctrl.calls)
	}

	// Safe restart: identical re-run inserts nothing.
	r := h.run(JobBackfill, "2026-12-10", "2026-12-16")
	if r.Inserted != 0 || r.Updated != 0 || r.Unchanged == 0 {
		t.Fatalf("re-run not idempotent: %+v", r)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_auction_sessions`); v != "22" { // 12 spicesinfo + 10 spices board
		t.Fatalf("duplicates created: %s", v)
	}
	if v := h.scalar(`SELECT MAX(revision) FROM pulse_auction_daily`); v != "1" {
		t.Fatalf("revision bumped without change: %s", v)
	}
}

func TestCorrectionAndDelayedPublication(t *testing.T) {
	h := newHarness(t)
	h.run(JobBackfill, "2026-12-10", "2026-12-16")

	// Historical correction on 2026-12-16.
	h.fs.set(func() {
		day := h.fs.days[len(h.fs.days)-1]
		day["avgPrice"] = json.Number("2550.00")
	})
	r := h.run(JobReconciliation, "2026-12-15", "2026-12-16")
	if r.Updated != 1 {
		t.Fatalf("expected 1 corrected day, got %+v", r)
	}
	if v := h.scalar(`SELECT CONCAT(revision,' ',avg_price) FROM pulse_auction_daily WHERE source='spicesinfo' AND auction_date='2026-12-16'`); v != "2 2550.0000" {
		t.Fatalf("correction: %s", v)
	}
	if v := h.scalar(`SELECT change_count FROM pulse_source_observations WHERE source='spicesinfo' AND auction_date='2026-12-16'`); v != "1" {
		t.Fatalf("change_count %s", v)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_events WHERE event_type=?`, EvRecordsCorrected); v == "0" {
		t.Fatal("no correction event")
	}

	// Today (2026-12-17) is not yet published at the morning check.
	h.now = time.Date(2026, 12, 17, 13, 40, 0, 0, h.syncer.Cfg.Loc)
	r = h.run(JobMorning, "2026-12-17", "2026-12-17")
	if len(r.Pending) != 1 || r.Pending[0] != "2026-12-17" {
		t.Fatalf("pending %+v", r.Pending)
	}
	if a := h.scalar(`SELECT availability FROM pulse_source_observations WHERE source='spicesinfo' AND auction_date='2026-12-17'`); a != AvailPending {
		t.Fatalf("today = %s", a)
	}

	// Published late, picked up by the retry window.
	h.fs.set(func() {
		day := map[string]any{}
		for k, v := range h.fs.days[len(h.fs.days)-1] {
			day[k] = v
		}
		day["date"] = "2026-12-17"
		h.fs.days = append(h.fs.days, day)
	})
	h.now = time.Date(2026, 12, 17, 19, 20, 0, 0, h.syncer.Cfg.Loc)
	h.run(JobRetry, "2026-12-17", "2026-12-17")
	o, err := h.store.GetObservation(context.Background(), "spicesinfo", "2026-12-17")
	if err != nil || o.Availability != AvailAvailable || o.FirstAvailableAt == nil || o.PublicationDelayMinutes == nil ||
		*o.PublicationDelayMinutes != 19*60+20 || o.CheckCount != 2 {
		t.Fatalf("observation %+v err %v", o, err)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_events WHERE event_type=?`, EvAuctionAvailable); v == "0" {
		t.Fatal("no auction.data.available event")
	}

	// Source outage: recorded, availability event, previous data kept.
	h.fs.set(func() { h.fs.down = true })
	r = h.run(JobRetry, "2026-12-17", "2026-12-17")
	if r.Status() != "failed" {
		t.Fatalf("outage run status %s", r.Status())
	}
	if a := h.scalar(`SELECT CONCAT(availability,' ',last_http_status) FROM pulse_source_observations WHERE source='spicesinfo' AND auction_date='2026-12-17'`); a != "available 502" {
		t.Fatalf("outage observation %s", a)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_events WHERE event_type=? AND payload LIKE '%"available":false%'`, EvSourceAvailability); v == "0" {
		t.Fatal("no source availability change event")
	}
}

func TestGradeMappingAndAutomaticIdempotentPublishing(t *testing.T) {
	h := newHarness(t)
	if _, err := h.db.Exec(`INSERT INTO pulse_grade_mappings (source, external_grade, external_size, control_product_id, control_grade_id)
		VALUES ('*','AGEB','8mm','prd_card','grd_8mm')`); err != nil {
		t.Fatal(err)
	}
	h.writeCSV("feed.csv", "date,auctioneer,grade,size,quantity_sold,price\n"+
		"2026-12-16,A,AGEB,8mm,100.5,3100.25\n"+
		"2026-12-16,B,AGEB,8mm,49.5,2999.75\n"+
		"2026-12-16,A,7mm,,10,2800\n"+ // exact Control name → mapped
		"2026-12-16,A,Mystery,,5,2000\n") // unmapped → never published

	h.run(JobBackfill, "2026-12-10", "2026-12-16")
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_grade_prices WHERE mapping_status='unmapped'`); v != "1" {
		t.Fatalf("unmapped rows %s", v)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_events WHERE event_type=?`, EvGradeUnmapped); v != "1" {
		t.Fatalf("unmapped events %s", v)
	}
	if got := h.ctrl.prices["2026-12-16|grd_8mm"]; got != "3067.09" { // 3067.085 weighted, Control rounds to 2dp
		t.Fatalf("8mm price %q", got)
	}
	if got := h.ctrl.prices["2026-12-16|grd_7mm"]; got != "2800.00" {
		t.Fatalf("7mm price %q", got)
	}
	if len(h.ctrl.prices) != 2 {
		t.Fatalf("unexpected published prices %v", h.ctrl.prices)
	}
	if v := h.scalar(`SELECT CONCAT(price,' ',status,' ',source_rows) FROM pulse_publish_history WHERE control_grade_id='grd_8mm'`); v != "3067.0850 inserted 2" {
		t.Fatalf("history %s", v)
	}

	// Idempotent: same data → no new Control call or history row.
	calls := h.ctrl.calls
	h.run(JobReconciliation, "2026-12-15", "2026-12-16")
	if h.ctrl.calls != calls || h.scalar(`SELECT COUNT(*) FROM pulse_publish_history`) != "2" {
		t.Fatalf("re-published unchanged prices (calls %d→%d)", calls, h.ctrl.calls)
	}

	// Control down: recorded as failed and retried on the next run.
	h.writeCSV("feed.csv", "date,auctioneer,grade,size,quantity_sold,price\n2026-12-16,A,AGEB,8mm,100,3200\n2026-12-16,A,7mm,,10,2800\n")
	h.ctrl.fail = true
	r := h.run(JobReconciliation, "2026-12-15", "2026-12-16")
	if r.Status() != "partial" || h.scalar(`SELECT COUNT(*) FROM pulse_publish_history WHERE status='failed'`) != "1" {
		t.Fatalf("failure not recorded: %s", r.Status())
	}
	h.ctrl.fail = false
	h.run(JobReconciliation, "2026-12-15", "2026-12-16")
	if got := h.ctrl.prices["2026-12-16|grd_8mm"]; got != "3200.00" {
		t.Fatalf("retry did not publish, got %q", got)
	}
	if v := h.scalar(`SELECT status FROM pulse_publish_history ORDER BY id DESC LIMIT 1`); v != "updated" {
		t.Fatalf("last status %s", v)
	}

	// Mapping becomes invalid when the Control grade disappears (never auto-created).
	h.ctrl.grades = h.ctrl.grades[1:]
	h.syncer.catalog = nil
	h.run(JobReconciliation, "2026-12-15", "2026-12-16")
	if v := h.scalar(`SELECT mapping_status FROM pulse_grade_prices WHERE external_grade='AGEB'`); v != MappingInvalid {
		t.Fatalf("mapping status %s", v)
	}
	if v := h.scalar(`SELECT COUNT(*) FROM pulse_events WHERE event_type=?`, EvGradeMapping); v == "0" {
		t.Fatal("no mapping change event")
	}
}

func TestReadOnlyAPIAndInternalAuth(t *testing.T) {
	h := newHarness(t)
	h.run(JobBackfill, "2026-12-10", "2026-12-16")
	srv := httptest.NewServer(h.api.Handler())
	defer srv.Close()

	get := func(path string, token string) (int, map[string]any) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if token != "" {
			req.Header.Set(InternalTokenHeader, token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body
	}
	if code, _ := get("/health", ""); code != 200 {
		t.Fatalf("health %d", code)
	}
	if code, _ := get("/ready", ""); code != 200 {
		t.Fatalf("ready %d", code)
	}
	if code, _ := get("/api/v1/prices/daily", ""); code != 401 {
		t.Fatalf("missing internal token: %d", code)
	}
	paths := []string{"/api/v1/overview", "/api/v1/prices/daily?from=2026-12-10&to=2026-12-16", "/api/v1/prices/history?from=2026-12-01",
		"/api/v1/auctions?auctioneer=spices&page=1&page_size=5", "/api/v1/grades/prices", "/api/v1/grades/mappings", "/api/v1/sync/status",
		"/api/v1/sync/history", "/api/v1/sources/status", "/api/v1/sources/publication-times", "/api/v1/publishing/history",
		"/api/v1/logs?level=info", "/api/v1/raw-responses", "/api/v1/raw-responses/1"}
	for _, p := range paths {
		if code, body := get(p, "internal-secret"); code != 200 || body["success"] != true {
			t.Errorf("%s → %d %v", p, code, body["message"])
		}
	}
	_, body := get("/api/v1/prices/daily?from=2026-12-16&to=2026-12-16", "internal-secret")
	item := body["data"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["avg_price"] != "2547.28" || item["min_price"] != "2056" {
		t.Fatalf("decimals must be strings: %v", item)
	}
	if code, _ := get("/api/v1/prices/daily?from=bad", "internal-secret"); code != 400 {
		t.Fatalf("bad date → %d", code)
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		req, _ := http.NewRequest(m, srv.URL+"/api/v1/sync/status", nil)
		req.Header.Set(InternalTokenHeader, "internal-secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s allowed: %d", m, resp.StatusCode)
		}
	}
}

// ---- SSE ----

type sseFrame struct{ id, event, data string }

func readFrames(t *testing.T, sc *bufio.Scanner, n int, timeout time.Duration) []sseFrame {
	t.Helper()
	out := make(chan []sseFrame, 1)
	go func() {
		var frames []sseFrame
		var cur sseFrame
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if cur.event != "" {
					frames = append(frames, cur)
					if len(frames) == n {
						out <- frames
						return
					}
				}
				cur = sseFrame{}
			case strings.HasPrefix(line, "id: "):
				cur.id = line[4:]
			case strings.HasPrefix(line, "event: "):
				cur.event = line[7:]
			case strings.HasPrefix(line, "data: "):
				cur.data = line[6:]
			}
		}
		out <- frames
	}()
	select {
	case f := <-out:
		return f
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for %d SSE frames", n)
		return nil
	}
}

func openStream(t *testing.T, ctx context.Context, url, lastID string) (*http.Response, *bufio.Scanner) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/v1/events", nil)
	req.Header.Set(InternalTokenHeader, "internal-secret")
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type %q", ct)
	}
	return resp, bufio.NewScanner(resp.Body)
}

func TestSSEStreamReplayAndDisconnect(t *testing.T) {
	h := newHarness(t)
	srv := httptest.NewServer(h.api.Handler())
	defer srv.Close()
	hub := h.syncer.Hub

	ctx1, cancel1 := context.WithCancel(context.Background())
	resp, sc := openStream(t, ctx1, srv.URL, "")
	if f := readFrames(t, sc, 1, 2*time.Second); f[0].event != "stream.ready" {
		t.Fatalf("first frame %+v", f)
	}
	e1 := hub.Publish(context.Background(), EvAuctionAvailable, "info", map[string]any{"auction_date": "2026-12-17", "source": "spicesinfo", "status": "available"})
	f := readFrames(t, sc, 1, 2*time.Second)
	if f[0].event != EvAuctionAvailable || f[0].id != fmt.Sprint(e1.ID) || !strings.Contains(f[0].data, `"auction_date":"2026-12-17"`) {
		t.Fatalf("live frame %+v", f[0])
	}
	// Heartbeats keep flowing (comment lines) while idle.
	time.Sleep(120 * time.Millisecond)
	cancel1()
	resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for hub.Clients() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.Clients() != 0 {
		t.Fatal("disconnected client not cleaned up")
	}

	// Missed while offline, then replayed via Last-Event-ID.
	e2 := hub.Publish(context.Background(), EvSyncStarted, "info", map[string]any{"run_id": 1})
	e3 := hub.Publish(context.Background(), EvSyncCompleted, "info", map[string]any{"run_id": 1})
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	resp2, sc2 := openStream(t, ctx2, srv.URL, fmt.Sprint(e1.ID))
	defer resp2.Body.Close()
	f = readFrames(t, sc2, 3, 2*time.Second)
	if f[0].id != fmt.Sprint(e2.ID) || f[1].id != fmt.Sprint(e3.ID) || f[2].event != "stream.ready" {
		t.Fatalf("replay %+v", f)
	}
}

func TestHubDropsSlowConsumer(t *testing.T) {
	h := newHarness(t)
	hub := NewHub(h.store, util.NewLogger("error"), 2)
	ch := hub.Subscribe()
	for i := 0; i < 5; i++ {
		hub.Publish(context.Background(), EvSourceChecked, "info", map[string]any{"i": i})
	}
	if hub.Clients() != 0 {
		t.Fatal("slow consumer not dropped")
	}
	n := 0
	for range ch {
		n++
	}
	if n != 2 {
		t.Fatalf("buffered %d, want 2 (bounded)", n)
	}
	hub.Unsubscribe(ch) // safe after drop
}
