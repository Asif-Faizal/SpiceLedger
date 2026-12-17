package pulse

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"

	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
	"github.com/Asif-Faizal/SpiceLedger-Backend/pulse/source"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

// Availability values for pulse_source_observations.
const (
	AvailAvailable   = "available"
	AvailPartial     = "partial"
	AvailPending     = "pending"
	AvailNoAuction   = "no_auction"
	AvailEmpty       = "empty"
	AvailUnavailable = "unavailable"
	AvailMissing     = "missing" // was published, later absent
)

// Syncer runs collection, normalisation, validation, monitoring and publishing. Runs are serialised.
type Syncer struct {
	Store        *Store
	Hub          *Hub
	Primary      source.AuctionSource
	Validators   []source.AuctionSource
	GradeSources []source.GradeSource
	Control      ControlAPI
	Cfg          *Config
	Logger       util.Logger
	Now          func() time.Time

	mu        sync.Mutex
	running   string
	sourceUp  map[string]bool
	catalog   *Catalog
	catalogAt time.Time
	stateMu   sync.Mutex
}

func (s *Syncer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Running returns the trigger of the run in progress ("" when idle).
func (s *Syncer) Running() string {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.running
}

// Catalog returns the last loaded Control catalog.
func (s *Syncer) Catalog() *Catalog {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.catalog
}

// Today returns today's date in the Pulse timezone.
func (s *Syncer) Today() time.Time {
	n := s.now().In(s.Cfg.Loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, s.Cfg.Loc)
}

func dates(from, to time.Time) []string {
	var out []string
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(dateLayout))
	}
	return out
}

// Run synchronises [from,to] and returns the run statistics.
func (s *Syncer) Run(ctx context.Context, trigger string, from, to time.Time) (*RunStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stateMu.Lock()
	s.running = trigger
	s.stateMu.Unlock()
	defer func() {
		s.stateMu.Lock()
		s.running = ""
		s.stateMu.Unlock()
	}()

	run := &RunStats{Trigger: trigger, From: from, To: to, Pending: []string{}}
	id, err := s.Store.CreateRun(ctx, trigger, from, to)
	if err != nil {
		return nil, fmt.Errorf("create run: %w", err)
	}
	run.ID = id
	s.Hub.Publish(ctx, EvSyncStarted, "info", map[string]any{
		"run_id": id, "trigger": trigger, "from": from.Format(dateLayout), "to": to.Format(dateLayout)})

	s.collectAuctions(ctx, run)
	s.collectGrades(ctx, run)
	if s.Cfg.AutoPublish {
		s.publish(ctx, run)
	}

	if err := s.Store.FinishRun(context.WithoutCancel(ctx), run); err != nil {
		s.Logger.Service().Error().Err(err).Int64("run_id", id).Msg("finish run")
	}
	payload := map[string]any{"run_id": id, "trigger": trigger, "status": run.Status(), "fetched": run.Fetched,
		"inserted": run.Inserted, "updated": run.Updated, "unchanged": run.Unchanged, "published": run.Published,
		"errors": len(run.Errors), "pending_dates": run.Pending}
	if run.Status() == "failed" {
		s.Hub.Publish(ctx, EvSyncFailed, "error", payload)
	} else {
		s.Hub.Publish(ctx, EvSyncCompleted, "info", payload)
	}
	return run, nil
}

func (s *Syncer) fail(ctx context.Context, run *RunStats, typ string, payload map[string]any, err error) {
	payload["error"] = err.Error()
	payload["run_id"] = run.ID
	run.Errors = append(run.Errors, err.Error())
	s.Hub.Publish(ctx, typ, "error", payload)
}

func (s *Syncer) saveRaws(ctx context.Context, run *RunStats, raws []source.Raw) []int64 {
	ids := make([]int64, len(raws))
	for i := range raws {
		id, err := s.Store.SaveRaw(ctx, run.ID, &raws[i])
		if err != nil {
			s.Logger.Database().Error().Err(err).Msg("save raw response")
		}
		ids[i] = id
	}
	return ids
}

func rawID(ids []int64, idx int) int64 {
	if idx >= 0 && idx < len(ids) {
		return ids[idx]
	}
	return 0
}

func (s *Syncer) setSourceUp(ctx context.Context, name string, up bool, status int, err error) {
	s.stateMu.Lock()
	if s.sourceUp == nil {
		s.sourceUp = map[string]bool{}
	}
	prev, known := s.sourceUp[name]
	s.sourceUp[name] = up
	s.stateMu.Unlock()
	if !known || prev != up {
		p := map[string]any{"source": name, "available": up, "http_status": status}
		level := "info"
		if err != nil {
			p["error"] = err.Error()
			level = "warn"
		}
		s.Hub.Publish(ctx, EvSourceAvailability, level, p)
	}
}

type fetched struct {
	src    source.AuctionSource
	res    *source.Result
	err    error
	rawIDs []int64
}

func lastStatus(res *source.Result) int {
	if res == nil || len(res.Raw) == 0 {
		return 0
	}
	return res.Raw[0].Status
}

func (s *Syncer) fetchAuction(ctx context.Context, run *RunStats, src source.AuctionSource) fetched {
	res, err := src.FetchAuctions(ctx, run.From, run.To)
	if res == nil {
		res = &source.Result{}
	}
	f := fetched{src: src, res: res, err: err, rawIDs: s.saveRaws(ctx, run, res.Raw)}
	status := lastStatus(res)
	p := map[string]any{"source": src.Name(), "run_id": run.ID, "http_status": status, "ok": err == nil, "days": len(res.Days)}
	if err != nil {
		p["error"] = err.Error()
	}
	s.Hub.Publish(ctx, EvSourceChecked, "info", p)
	s.setSourceUp(ctx, src.Name(), err == nil, status, err)
	if err != nil {
		typ := EvCollectError
		if status == 200 {
			typ = EvParseError
		}
		s.fail(ctx, run, typ, map[string]any{"source": src.Name()}, err)
	}
	return f
}

func (s *Syncer) storeDays(ctx context.Context, run *RunStats, f fetched) {
	name := f.src.Name()
	for i := range f.res.Days {
		d := &f.res.Days[i]
		run.Fetched++
		outcome, err := s.Store.UpsertDay(ctx, name, d, rawID(f.rawIDs, d.RawIndex))
		if err != nil {
			s.fail(ctx, run, EvCollectError, map[string]any{"source": name, "date": d.Date}, err)
			continue
		}
		run.count(outcome)
		changed := []string{}
		for j := range d.Sessions {
			sess := &d.Sessions[j]
			run.Fetched++
			so, err := s.Store.UpsertSession(ctx, name, sess, rawID(f.rawIDs, sess.RawIndex))
			if err != nil {
				s.fail(ctx, run, EvCollectError, map[string]any{"source": name, "date": d.Date, "auctioneer": sess.Auctioneer}, err)
				continue
			}
			run.count(so)
			if so == Updated {
				changed = append(changed, sess.Auctioneer)
			}
		}
		if outcome != Unchanged || len(changed) > 0 {
			s.Hub.Publish(ctx, EvRecordsUpserted, "info", map[string]any{"source": name, "auction_date": d.Date,
				"outcome": outcome, "sessions": len(d.Sessions), "run_id": run.ID})
		}
		if outcome == Updated || len(changed) > 0 {
			s.Hub.Publish(ctx, EvRecordsCorrected, "warn", map[string]any{"source": name, "auction_date": d.Date,
				"sessions_changed": changed, "run_id": run.ID})
		}
	}
}

func (s *Syncer) collectAuctions(ctx context.Context, run *RunStats) {
	primary := s.fetchAuction(ctx, run, s.Primary)
	s.storeDays(ctx, run, primary)

	var validators []fetched
	for _, v := range s.Validators {
		f := s.fetchAuction(ctx, run, v)
		s.storeDays(ctx, run, f)
		s.observe(ctx, run, f, nil)
		validators = append(validators, f)
	}
	partial := map[string]bool{}
	for _, v := range validators {
		if v.err == nil {
			for date := range s.validate(ctx, run, primary, v) {
				partial[date] = true
			}
		}
	}
	if p := s.observe(ctx, run, primary, partial); p != nil {
		run.Pending = p
	}
}

// observe records publication monitoring for every date of the run window and returns pending dates.
func (s *Syncer) observe(ctx context.Context, run *RunStats, f fetched, partial map[string]bool) []string {
	name := f.src.Name()
	now := s.now()
	status := lastStatus(f.res)
	byDate := map[string]*source.Day{}
	latest := ""
	for i := range f.res.Days {
		d := &f.res.Days[i]
		byDate[d.Date] = d
		if d.Date > latest {
			latest = d.Date
		}
	}
	today := s.Today().Format(dateLayout)
	yesterday := s.Today().AddDate(0, 0, -1).Format(dateLayout)
	var pending []string
	for _, date := range dates(run.From, run.To) {
		o, err := s.Store.GetObservation(ctx, name, date)
		if err != nil {
			s.Logger.Database().Error().Err(err).Msg("load observation")
			continue
		}
		if o == nil {
			o = &Observation{Source: name, AuctionDate: date, FirstCheckedAt: now}
		}
		o.LastCheckedAt = now
		o.CheckCount++
		o.LastHTTPStatus = status
		if f.err != nil {
			msg := f.err.Error()
			o.LastError = &msg
			if o.Availability == "" || o.Availability == AvailPending {
				o.Availability = AvailUnavailable
			}
			if o.FirstAvailableAt == nil {
				pending = append(pending, date)
			}
			s.saveObs(ctx, o)
			continue
		}
		o.LastError = nil
		o.LastSuccessAt = &now
		day := byDate[date]
		switch {
		case day != nil:
			hash := dayHash(day)
			for i := range day.Sessions {
				hash += sessionHash(&day.Sessions[i])
			}
			hash = source.HashBytes([]byte(hash))
			o.Availability = AvailAvailable
			if partial[date] {
				o.Availability = AvailPartial
				pending = append(pending, date)
			}
			if o.ContentHash != hash {
				if o.ContentHash != "" {
					o.ChangeCount++
				}
				o.LastModifiedAt = &now
				o.ContentHash = hash
			}
			pubAt, updAt := sourceTimes(day)
			if pubAt != nil {
				o.SourcePublishedAt = pubAt
			}
			if updAt != nil {
				o.SourceUpdatedAt = updAt
			}
			first := o.FirstAvailableAt == nil
			if first {
				o.FirstAvailableAt = &now
			}
			o.PublicationDelayMinutes = s.delay(date, o)
			if first {
				s.Hub.Publish(ctx, EvAuctionAvailable, "info", map[string]any{"auction_date": date, "source": name,
					"status": o.Availability, "sessions": len(day.Sessions), "publication_delay_minutes": o.PublicationDelayMinutes})
			}
		case o.FirstAvailableAt != nil:
			o.Availability = AvailMissing
			s.Hub.Publish(ctx, EvValidation, "warn", map[string]any{"source": name, "auction_date": date,
				"error": "previously published auction date no longer returned by source"})
		case len(f.res.Days) == 0 && f.res.Covered && date < yesterday:
			o.Availability = AvailEmpty // source answered with no data for an older date
		case date < latest || date < yesterday:
			o.Availability = AvailNoAuction // holiday / no auction that day
		default:
			o.Availability = AvailPending
			if date <= today {
				pending = append(pending, date)
			}
		}
		s.saveObs(ctx, o)
	}
	return pending
}

func (s *Syncer) saveObs(ctx context.Context, o *Observation) {
	if err := s.Store.SaveObservation(ctx, o); err != nil {
		s.Logger.Database().Error().Err(err).Str("date", o.AuctionDate).Msg("save observation")
	}
}

// sourceTimes returns the earliest session createdDate and latest updatedDate.
func sourceTimes(d *source.Day) (*time.Time, *time.Time) {
	var pub, upd *time.Time
	for _, x := range d.Sessions {
		if x.SourceCreatedAt != nil && (pub == nil || x.SourceCreatedAt.Before(*pub)) {
			pub = x.SourceCreatedAt
		}
		if x.SourceUpdatedAt != nil && (upd == nil || x.SourceUpdatedAt.After(*upd)) {
			upd = x.SourceUpdatedAt
		}
	}
	return pub, upd
}

// delay is minutes from the auction date's midnight (local) to publication: the source's own
// creation timestamp when available, else Pulse's first sighting if it was seen within 48 hours.
func (s *Syncer) delay(date string, o *Observation) *int {
	day, err := time.ParseInLocation(dateLayout, date, s.Cfg.Loc)
	if err != nil {
		return nil
	}
	at := o.SourcePublishedAt
	if at == nil && o.FirstAvailableAt != nil && o.FirstAvailableAt.Sub(day) < 48*time.Hour {
		at = o.FirstAvailableAt
	}
	if at == nil {
		return nil
	}
	m := int(at.Sub(day).Minutes())
	return &m
}

func near(a, b decimal.Decimal, tol decimal.Decimal) bool { return a.Sub(b).Abs().LessThanOrEqual(tol) }

// validate cross-checks primary sessions against an official source and fills the minimum price.
// It returns dates where the official source lists more sessions (primary is partial).
func (s *Syncer) validate(ctx context.Context, run *RunStats, primary, official fetched) map[string]bool {
	partial := map[string]bool{}
	if primary.err != nil {
		return partial
	}
	tol := decimal.New(1, -2)
	ref := map[string]*source.Day{}
	for i := range official.res.Days {
		ref[official.res.Days[i].Date] = &official.res.Days[i]
	}
	pname, oname := primary.src.Name(), official.src.Name()
	for i := range primary.res.Days {
		d := &primary.res.Days[i]
		od := ref[d.Date]
		if od == nil {
			continue
		}
		offSessions := map[string]source.Session{}
		for _, x := range od.Sessions {
			offSessions[source.Key(x.Auctioneer)] = x
		}
		var mismatches []string
		for _, x := range d.Sessions {
			key := source.Key(x.Auctioneer)
			o, ok := offSessions[key]
			if !ok {
				_ = s.Store.SetSessionValidation(ctx, pname, d.Date, key, "unvalidated", "not in "+oname, nil)
				continue
			}
			var diffs []string
			check := func(field string, a, b decimal.Decimal) {
				if !near(a, b, tol) {
					diffs = append(diffs, fmt.Sprintf("%s %s≠%s", field, a, b))
				}
			}
			check("avg", x.AvgPrice, o.AvgPrice)
			check("max", x.MaxPrice, o.MaxPrice)
			check("qty_sold", x.QtySold, o.QtySold)
			check("qty_arrived", x.QtyArrived, o.QtyArrived)
			if x.Lots != o.Lots {
				diffs = append(diffs, fmt.Sprintf("lots %d≠%d", x.Lots, o.Lots))
			}
			status, notes := "validated", "matches "+oname
			if len(diffs) > 0 {
				status, notes = "mismatch", oname+": "+strings.Join(diffs, ", ")
				mismatches = append(mismatches, x.Auctioneer+": "+strings.Join(diffs, ", "))
			}
			_ = s.Store.SetSessionValidation(ctx, pname, d.Date, key, status, notes, o.MinPrice)
		}
		dayStatus, dayNotes := "validated", "sessions match "+oname
		if len(od.Sessions) > len(d.Sessions) {
			partial[d.Date] = true
			dayStatus = "partial"
			dayNotes = fmt.Sprintf("%s lists %d sessions, %s %d", oname, len(od.Sessions), pname, len(d.Sessions))
		}
		if len(mismatches) > 0 {
			dayStatus, dayNotes = "mismatch", strings.Join(mismatches, "; ")
			s.Hub.Publish(ctx, EvValidation, "warn", map[string]any{"auction_date": d.Date, "source": pname,
				"reference": oname, "details": mismatches, "run_id": run.ID})
		}
		if err := s.Store.SetDayValidation(ctx, pname, d.Date, dayStatus, dayNotes, od.MinPrice); err != nil {
			s.Logger.Database().Error().Err(err).Msg("set day validation")
		}
	}
	return partial
}

// refreshCatalog reloads Control master data at most every minute.
func (s *Syncer) refreshCatalog(ctx context.Context) *Catalog {
	s.stateMu.Lock()
	cached, at := s.catalog, s.catalogAt
	s.stateMu.Unlock()
	if cached != nil && cached.Error == "" && s.now().Sub(at) < time.Minute {
		return cached
	}
	cat := LoadCatalog(ctx, s.Control, s.Cfg.ControlProductName)
	s.stateMu.Lock()
	s.catalog, s.catalogAt = cat, s.now()
	s.stateMu.Unlock()
	return cat
}

func (s *Syncer) collectGrades(ctx context.Context, run *RunStats) {
	if len(s.GradeSources) == 0 {
		return
	}
	cat := s.refreshCatalog(ctx)
	mappings, err := s.Store.ListMappings(ctx)
	if err != nil {
		s.fail(ctx, run, EvCollectError, map[string]any{"stage": "load mappings"}, err)
		return
	}
	for _, gs := range s.GradeSources {
		res, err := gs.FetchGrades(ctx, run.From, run.To)
		if res == nil {
			res = &source.Result{}
		}
		ids := s.saveRaws(ctx, run, res.Raw)
		if err != nil {
			s.fail(ctx, run, EvParseError, map[string]any{"source": gs.Name()}, err)
		}
		seen := map[string][]string{} // source|date → content hashes present in this fetch
		for i := range res.Grades {
			g := &res.Grades[i]
			srcName := gs.Name()
			if g.RawIndex >= 0 && g.RawIndex < len(res.Raw) {
				srcName = res.Raw[g.RawIndex].Source
			}
			r := Resolve(cat, mappings, srcName, g.ExternalGrade, g.ExternalSize)
			run.Fetched++
			outcome, prev, err := s.Store.UpsertGradePrice(ctx, srcName, g, r, rawID(ids, g.RawIndex))
			if err != nil {
				s.fail(ctx, run, EvCollectError, map[string]any{"source": srcName, "grade": g.ExternalGrade}, err)
				continue
			}
			run.count(outcome)
			seen[srcName+"|"+g.Date] = append(seen[srcName+"|"+g.Date], gradeHash(g))
			info := map[string]any{"source": srcName, "auction_date": g.Date, "external_grade": g.ExternalGrade,
				"external_size": g.ExternalSize, "status": r.Status, "previous_status": prev, "note": r.Note, "control_grade_id": r.GradeID}
			if prev != "" && prev != r.Status {
				s.Hub.Publish(ctx, EvGradeMapping, "info", info)
			}
			if (r.Status == MappingUnmapped || r.Status == MappingInvalid) && prev != r.Status {
				s.Hub.Publish(ctx, EvGradeUnmapped, "warn", info)
			}
		}
		// A feed is authoritative for the dates it carries: rows it no longer lists stop counting.
		for k, hashes := range seen {
			src, date, _ := strings.Cut(k, "|")
			n, err := s.Store.WithdrawGradeRows(ctx, src, date, hashes)
			if err != nil {
				s.fail(ctx, run, EvCollectError, map[string]any{"source": src, "date": date}, err)
			} else if n > 0 {
				s.Hub.Publish(ctx, EvRecordsCorrected, "warn", map[string]any{"source": src, "auction_date": date,
					"grade_rows_withdrawn": n, "run_id": run.ID})
			}
		}
	}
}

// publish sends genuine grade-wise weighted daily prices to Control. Overall auction benchmarks are
// never published. Prices equal to the last accepted publish are skipped (idempotent).
func (s *Syncer) publish(ctx context.Context, run *RunStats) {
	from, to := run.From.Format(dateLayout), run.To.Format(dateLayout)
	rows, err := s.Store.MappedGradeRows(ctx, from, to)
	if err != nil {
		s.fail(ctx, run, EvPublishFailed, map[string]any{"stage": "load grade rows"}, err)
		return
	}
	var pending []WeightedPrice
	for _, p := range WeightedAverages(rows) {
		last, ok, err := s.Store.LastPublishedPrice(ctx, p.Date, p.GradeID)
		if err != nil {
			s.fail(ctx, run, EvPublishFailed, map[string]any{"stage": "load history"}, err)
			return
		}
		if ok && last.Equal(p.Price) {
			continue
		}
		pending = append(pending, p)
	}
	if len(pending) == 0 {
		return
	}
	s.Hub.Publish(ctx, EvPublishStarted, "info", map[string]any{"run_id": run.ID, "count": len(pending)})
	counts := map[string]int{}
	for start := 0; start < len(pending); start += 500 {
		batch := pending[start:min(start+500, len(pending))]
		items := make([]*pb.DailyPriceUpsert, len(batch))
		for i, p := range batch {
			items[i] = &pb.DailyPriceUpsert{ProductId: p.ProductID, GradeId: p.GradeID, Date: p.Date,
				Price: p.Price.StringFixed(4), Source: "pulse"}
		}
		results, err := s.Control.UpsertDailyPrices(ctx, items)
		if err == nil && len(results) != len(batch) {
			err = errors.New("control returned an unexpected number of results")
		}
		for i, p := range batch {
			rec := &PublishRecord{AuctionDate: p.Date, ControlProductID: p.ProductID, ControlGradeID: p.GradeID,
				Price: p.Price.String(), QuantitySold: p.Qty.String(), SourceRows: p.Rows, SyncRunID: &run.ID}
			if err != nil {
				msg := err.Error()
				rec.Status, rec.Error = "failed", &msg
			} else {
				rec.Status, rec.PublishedPrice = results[i].GetStatus(), results[i].GetPrice()
				if e := results[i].GetError(); e != "" {
					rec.Error = &e
				}
			}
			counts[rec.Status]++
			if rec.Status != "failed" && rec.Status != "rejected" {
				run.Published++
			}
			if rec.Status == "rejected" {
				s.Hub.Publish(ctx, EvPublishFailed, "warn", map[string]any{"auction_date": p.Date, "control_grade_id": p.GradeID,
					"price": rec.Price, "error": rec.Error, "run_id": run.ID})
			}
			if ierr := s.Store.InsertPublish(ctx, rec); ierr != nil {
				s.Logger.Database().Error().Err(ierr).Msg("insert publish history")
			}
		}
		if err != nil {
			s.fail(ctx, run, EvPublishFailed, map[string]any{"count": len(batch)}, err)
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	payload := map[string]any{"run_id": run.ID}
	for _, k := range keys {
		payload[k] = counts[k]
	}
	if counts["failed"] == 0 {
		s.Hub.Publish(ctx, EvPublishSucceeded, "info", payload)
	}
}
