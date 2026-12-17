package pulse

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

// InternalTokenHeader authenticates Gateway → Pulse calls on the private network.
const InternalTokenHeader = "X-Pulse-Internal-Token"

// API serves Pulse's read-only REST and SSE endpoints.
type API struct {
	Store     *Store
	Syncer    *Syncer
	Scheduler *Scheduler
	Hub       *Hub
	Cfg       *Config
	Logger    util.Logger
	Started   time.Time
}

// Handler returns the HTTP handler. Every route is GET-only: Pulse Desk cannot mutate anything.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.health)
	mux.HandleFunc("GET /ready", a.ready)
	api := map[string]http.HandlerFunc{
		"/api/v1/overview":                  a.overview,
		"/api/v1/prices/daily":              a.pricesDaily,
		"/api/v1/prices/history":            a.pricesHistory,
		"/api/v1/auctions":                  a.auctions,
		"/api/v1/grades/prices":             a.gradePrices,
		"/api/v1/grades/mappings":           a.gradeMappings,
		"/api/v1/sync/status":               a.syncStatus,
		"/api/v1/sync/history":              a.syncHistory,
		"/api/v1/sources/status":            a.sourcesStatus,
		"/api/v1/sources/publication-times": a.publicationTimes,
		"/api/v1/publishing/history":        a.publishingHistory,
		"/api/v1/logs":                      a.logs,
		"/api/v1/raw-responses":             a.rawList,
		"/api/v1/raw-responses/{id}":        a.rawGet,
		"/api/v1/events":                    a.events,
	}
	for path, h := range api {
		mux.Handle("GET "+path, a.internalAuth(h))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			util.WriteJSONResponse(w, http.StatusMethodNotAllowed, false, "pulse is read-only", nil)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *API) internalAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := a.Cfg.Base.PulseInternalToken
		if want != "" {
			got := r.Header.Get(InternalTokenHeader)
			if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
				util.WriteJSONResponse(w, http.StatusUnauthorized, false, "unauthorized", nil)
				return
			}
		}
		next(w, r)
	})
}

func ok(w http.ResponseWriter, data any) { util.WriteJSONResponse(w, http.StatusOK, true, "", data) }

func fail(w http.ResponseWriter, code int, msg string) {
	util.WriteJSONResponse(w, code, false, msg, nil)
}

func (a *API) serverError(w http.ResponseWriter, err error) {
	a.Logger.Service().Error().Err(err).Msg("pulse api")
	fail(w, http.StatusInternalServerError, "internal error")
}

// Page is a paginated list.
type Page[T any] struct {
	Items    []T `json:"items"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Total    int `json:"total"`
}

func parseFilter(r *http.Request) (Filter, error) {
	q := r.URL.Query()
	f := Filter{
		From: q.Get("from"), To: q.Get("to"), Source: q.Get("source"), Auctioneer: q.Get("auctioneer"),
		Product: q.Get("product"), Grade: q.Get("grade"), Status: q.Get("status"), Type: q.Get("type"), Level: q.Get("level"),
		Page: 1, PageSize: 50,
	}
	if d := q.Get("date"); d != "" {
		f.From, f.To = d, d
	}
	for _, d := range []string{f.From, f.To} {
		if d != "" {
			if _, err := time.Parse(dateLayout, d); err != nil {
				return f, fmt.Errorf("dates must be YYYY-MM-DD")
			}
		}
	}
	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, fmt.Errorf("invalid page")
		}
		f.Page = n
	}
	if v := q.Get("page_size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			return f, fmt.Errorf("page_size must be 1..500")
		}
		f.PageSize = n
	}
	return f, nil
}

func list[T any](a *API, w http.ResponseWriter, r *http.Request, fn func(context.Context, Filter) ([]T, int, error), mod func(*Filter)) {
	f, err := parseFilter(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if mod != nil {
		mod(&f)
	}
	items, total, err := fn(r.Context(), f)
	if err != nil {
		a.serverError(w, err)
		return
	}
	ok(w, Page[T]{Items: items, Page: f.Page, PageSize: f.PageSize, Total: total})
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{"service": "pulse", "status": "operational"})
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.Store.Ping(ctx); err != nil {
		util.WriteJSONResponse(w, http.StatusServiceUnavailable, false, "database unavailable", map[string]any{"ready": false})
		return
	}
	ok(w, map[string]any{"ready": true})
}

func (a *API) pricesDaily(w http.ResponseWriter, r *http.Request) {
	list(a, w, r, func(ctx context.Context, f Filter) ([]DailyPrice, int, error) {
		return a.Store.ListDaily(ctx, f, false)
	}, nil)
}

// pricesHistory returns ascending day benchmarks and, per auctioneer, session series for charts.
func (a *API) pricesHistory(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if f.From == "" {
		f.From = a.Syncer.Today().AddDate(0, 0, -30).Format(dateLayout)
	}
	if f.Source == "" {
		f.Source = a.Syncer.Primary.Name()
	}
	f.Page, f.PageSize = 1, 500
	days, _, err := a.Store.ListDaily(r.Context(), f, true)
	if err != nil {
		a.serverError(w, err)
		return
	}
	sessions, _, err := a.Store.ListSessions(r.Context(), f)
	if err != nil {
		a.serverError(w, err)
		return
	}
	byAuctioneer := map[string][]Session{}
	for _, s := range sessions {
		byAuctioneer[s.Auctioneer] = append(byAuctioneer[s.Auctioneer], s)
	}
	type series struct {
		Auctioneer string    `json:"auctioneer"`
		Points     []Session `json:"points"`
	}
	out := []series{}
	for name, pts := range byAuctioneer {
		sort.Slice(pts, func(i, j int) bool { return pts[i].AuctionDate < pts[j].AuctionDate })
		out = append(out, series{Auctioneer: name, Points: pts})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Auctioneer < out[j].Auctioneer })
	ok(w, map[string]any{"source": f.Source, "from": f.From, "to": f.To, "days": days, "auctioneers": out})
}

func (a *API) auctions(w http.ResponseWriter, r *http.Request) {
	list(a, w, r, a.Store.ListSessions, nil)
}

func (a *API) gradePrices(w http.ResponseWriter, r *http.Request) {
	list(a, w, r, a.Store.ListGradePrices, nil)
}

func (a *API) gradeMappings(w http.ResponseWriter, r *http.Request) {
	mappings, err := a.Store.ListMappings(r.Context())
	if err != nil {
		a.serverError(w, err)
		return
	}
	if mappings == nil {
		mappings = []Mapping{}
	}
	unmapped, _, err := a.Store.ListGradePrices(r.Context(), Filter{Status: MappingUnmapped, Page: 1, PageSize: 200})
	if err != nil {
		a.serverError(w, err)
		return
	}
	invalid, _, err := a.Store.ListGradePrices(r.Context(), Filter{Status: MappingInvalid, Page: 1, PageSize: 200})
	if err != nil {
		a.serverError(w, err)
		return
	}
	ok(w, map[string]any{
		"mappings":           mappings,
		"control_catalog":    a.Syncer.Catalog(),
		"control_product":    a.Cfg.ControlProductName,
		"unmapped":           append(unmapped, invalid...),
		"managed_by":         "migrations (pulse_grade_mappings); read-only in Pulse Desk",
		"grade_data_sources": a.gradeSourceNames(),
	})
}

func (a *API) gradeSourceNames() []string {
	out := []string{}
	for _, g := range a.Syncer.GradeSources {
		out = append(out, g.Name())
	}
	return out
}

func (a *API) syncStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	last, err := a.Store.LastRun(ctx, "")
	if err != nil {
		a.serverError(w, err)
		return
	}
	lastOK, err := a.Store.LastRun(ctx, "success")
	if err != nil {
		a.serverError(w, err)
		return
	}
	pending, _, err := a.Store.ListObservations(ctx, Filter{Source: a.Syncer.Primary.Name(), Status: AvailPending, Page: 1, PageSize: 31})
	if err != nil {
		a.serverError(w, err)
		return
	}
	unavailable, _, _ := a.Store.ListObservations(ctx, Filter{Source: a.Syncer.Primary.Name(), Status: AvailUnavailable, Page: 1, PageSize: 31})
	pendingDates := []string{}
	for _, o := range append(pending, unavailable...) {
		pendingDates = append(pendingDates, o.AuctionDate)
	}
	ok(w, map[string]any{
		"timezone":         a.Cfg.Timezone,
		"running":          a.Syncer.Running(),
		"schedules":        a.Scheduler.Schedules(),
		"last_run":         last,
		"last_success_run": lastOK,
		"pending_dates":    pendingDates,
		"backfill_days":    a.Cfg.BackfillDays,
		"auto_publish":     a.Cfg.AutoPublish,
		"configured_via":   "environment variables",
		"started_at":       a.Started.In(a.Cfg.Loc),
		"sse_clients":      a.Hub.Clients(),
	})
}

func (a *API) syncHistory(w http.ResponseWriter, r *http.Request) {
	list(a, w, r, a.Store.ListRuns, nil)
}

func (a *API) sourceNames() []string {
	names := []string{a.Syncer.Primary.Name()}
	for _, v := range a.Syncer.Validators {
		names = append(names, v.Name())
	}
	for _, g := range a.Syncer.GradeSources {
		names = append(names, g.Name())
	}
	return names
}

// SourceStatus summarises one source's health.
type SourceStatus struct {
	Source            string       `json:"source"`
	Role              string       `json:"role"`
	Available         bool         `json:"available"`
	LastCheck         *RawMeta     `json:"last_check"`
	LastSuccessAt     *time.Time   `json:"last_success_at"`
	LatestAuctionDate *string      `json:"latest_auction_date"`
	LatestObservation *Observation `json:"latest_observation"`
	RecentErrors      int          `json:"recent_errors_24h"`
}

func (a *API) sourceStatuses(ctx context.Context) ([]SourceStatus, error) {
	roles := map[string]string{a.Syncer.Primary.Name(): "primary"}
	for _, v := range a.Syncer.Validators {
		roles[v.Name()] = "validation"
	}
	for _, g := range a.Syncer.GradeSources {
		roles[g.Name()] = "grade_feed"
	}
	since := time.Now().Add(-24 * time.Hour).UTC()
	out := []SourceStatus{}
	for _, name := range a.sourceNames() {
		st := SourceStatus{Source: name, Role: roles[name]}
		raws, _, err := a.Store.ListRaw(ctx, Filter{Source: name, Page: 1, PageSize: 1})
		if err != nil {
			return nil, err
		}
		if len(raws) > 0 {
			st.LastCheck = &raws[0]
			st.Available = raws[0].Error == nil && raws[0].HTTPStatus >= 200 && raws[0].HTTPStatus < 400
		}
		var t sql.NullTime
		if err := a.Store.db.QueryRowContext(ctx, `SELECT MAX(fetched_at) FROM pulse_raw_responses WHERE source LIKE ? AND error IS NULL
			AND http_status BETWEEN 200 AND 399`, like(name)).Scan(&t); err != nil {
			return nil, err
		}
		st.LastSuccessAt = a.Store.nt(t)
		if err := a.Store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pulse_raw_responses WHERE source LIKE ? AND fetched_at >= ?
			AND (error IS NOT NULL OR http_status >= 400 OR http_status = 0)`, like(name), since).Scan(&st.RecentErrors); err != nil {
			return nil, err
		}
		obs, _, err := a.Store.ListObservations(ctx, Filter{Source: name, Page: 1, PageSize: 1})
		if err != nil {
			return nil, err
		}
		if len(obs) > 0 {
			st.LatestObservation = &obs[0]
		}
		var latest sql.NullTime
		if err := a.Store.db.QueryRowContext(ctx, `SELECT MAX(auction_date) FROM pulse_source_observations WHERE source=? AND
			availability IN ('available','partial')`, name).Scan(&latest); err != nil {
			return nil, err
		}
		if latest.Valid {
			d := latest.Time.Format(dateLayout)
			st.LatestAuctionDate = &d
		}
		out = append(out, st)
	}
	return out, nil
}

func (a *API) sourcesStatus(w http.ResponseWriter, r *http.Request) {
	st, err := a.sourceStatuses(r.Context())
	if err != nil {
		a.serverError(w, err)
		return
	}
	ok(w, st)
}

// publicationTimes lists observations with a summary of when the primary source usually publishes,
// to tune polling (cron itself stays environment-configured).
func (a *API) publicationTimes(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	items, total, err := a.Store.ListObservations(r.Context(), f)
	if err != nil {
		a.serverError(w, err)
		return
	}
	recent, _, err := a.Store.ListObservations(r.Context(), Filter{Source: a.Syncer.Primary.Name(), Page: 1, PageSize: 60})
	if err != nil {
		a.serverError(w, err)
		return
	}
	ok(w, map[string]any{"items": items, "page": f.Page, "page_size": f.PageSize, "total": total,
		"summary": SummarizeDelays(recent)})
}

// DelaySummary describes observed publication delays (minutes after local midnight of the auction date).
type DelaySummary struct {
	Samples         int     `json:"samples"`
	MedianMinutes   *int    `json:"median_minutes"`
	EarliestMinutes *int    `json:"earliest_minutes"`
	LatestMinutes   *int    `json:"latest_minutes"`
	MedianTimeOfDay *string `json:"median_time_of_day"`
	SuggestedPoll   *string `json:"suggested_first_poll"`
}

// SummarizeDelays computes delay statistics used to tune polling in future.
func SummarizeDelays(obs []Observation) DelaySummary {
	var v []int
	for _, o := range obs {
		if o.PublicationDelayMinutes != nil && *o.PublicationDelayMinutes >= 0 {
			v = append(v, *o.PublicationDelayMinutes)
		}
	}
	s := DelaySummary{Samples: len(v)}
	if len(v) == 0 {
		return s
	}
	sort.Ints(v)
	med, lo, hi := v[len(v)/2], v[0], v[len(v)-1]
	s.MedianMinutes, s.EarliestMinutes, s.LatestMinutes = &med, &lo, &hi
	hm := func(m int) *string {
		m %= 24 * 60
		t := fmt.Sprintf("%02d:%02d", m/60, m%60)
		return &t
	}
	s.MedianTimeOfDay = hm(med)
	s.SuggestedPoll = hm(lo + 5)
	return s
}

func (a *API) publishingHistory(w http.ResponseWriter, r *http.Request) {
	list(a, w, r, a.Store.ListPublish, nil)
}

func (a *API) logs(w http.ResponseWriter, r *http.Request) { list(a, w, r, a.Store.ListEvents, nil) }

func (a *API) rawList(w http.ResponseWriter, r *http.Request) { list(a, w, r, a.Store.ListRaw, nil) }

func (a *API) rawGet(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusBadRequest, "invalid id")
		return
	}
	raw, err := a.Store.GetRaw(r.Context(), id)
	if err != nil {
		a.serverError(w, err)
		return
	}
	if raw == nil {
		fail(w, http.StatusNotFound, "not found")
		return
	}
	ok(w, raw)
}

// overview is the single dashboard snapshot that precedes SSE updates.
func (a *API) overview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	primary := a.Syncer.Primary.Name()
	latest, _, err := a.Store.ListDaily(ctx, Filter{Source: primary, Page: 1, PageSize: 1}, false)
	if err != nil {
		a.serverError(w, err)
		return
	}
	var latestDay *DailyPrice
	var sessions []Session
	if len(latest) > 0 {
		latestDay = &latest[0]
		sessions, _, err = a.Store.ListSessions(ctx, Filter{Source: primary, From: latestDay.AuctionDate, To: latestDay.AuctionDate, Page: 1, PageSize: 50})
		if err != nil {
			a.serverError(w, err)
			return
		}
	}
	today := a.Syncer.Today().Format(dateLayout)
	todayObs, err := a.Store.GetObservation(ctx, primary, today)
	if err != nil {
		a.serverError(w, err)
		return
	}
	lastOK, _ := a.Store.LastRun(ctx, "success")
	lastRun, _ := a.Store.LastRun(ctx, "")
	pubs, _, err := a.Store.ListPublish(ctx, Filter{Page: 1, PageSize: 1})
	if err != nil {
		a.serverError(w, err)
		return
	}
	var lastPub *PublishRecord
	if len(pubs) > 0 {
		lastPub = &pubs[0]
	}
	sources, err := a.sourceStatuses(ctx)
	if err != nil {
		a.serverError(w, err)
		return
	}
	todayStatus := "not_checked"
	if todayObs != nil {
		todayStatus = todayObs.Availability
	}
	lastEvent, _ := a.Store.LatestEventID(ctx)
	ok(w, map[string]any{
		"latest_auction":    latestDay,
		"latest_sessions":   sessions,
		"today":             today,
		"today_status":      todayStatus,
		"today_observation": todayObs,
		"last_success_run":  lastOK,
		"last_run":          lastRun,
		"last_publish":      lastPub,
		"sources":           sources,
		"running":           a.Syncer.Running(),
		"timezone":          a.Cfg.Timezone,
		"last_event_id":     lastEvent,
		"benchmark_note":    "Overall auction averages are benchmarks only and are never published as grade prices.",
	})
}
