package source

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// SpicesinfoName is the attribution for Spicesinfo records.
const SpicesinfoName = "spicesinfo"

// Spicesinfo reads the public Spicesinfo API (small cardamom e-auctions).
//
// Endpoints (found in the site's frontend bundle):
//   - /auction-history/daily?from=&to=  day totals with per-auctioneer sessions
//   - /auction-all/{page}/{size}        per-session records with id, createdDate and updatedDate (newest first)
//
// Neither endpoint carries grade-level, lot-level or quality data, so this adapter never emits grade prices.
type Spicesinfo struct {
	BaseURL  string
	HTTP     *HTTPClient
	Headers  map[string]string
	PageSize int
	MaxPages int
}

// NewSpicesinfo returns an adapter for baseURL.
func NewSpicesinfo(baseURL string, client *HTTPClient, headers map[string]string) *Spicesinfo {
	h := map[string]string{"Accept": "application/json"}
	for k, v := range headers {
		h[k] = v
	}
	return &Spicesinfo{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: client, Headers: h, PageSize: 50, MaxPages: 6}
}

func (s *Spicesinfo) Name() string { return SpicesinfoName }

type siDaily struct {
	Days []struct {
		Date     string      `json:"date"`
		AvgPrice json.Number `json:"avgPrice"`
		MaxPrice json.Number `json:"maxPrice"`
		QtySold  json.Number `json:"qtySold"`
		Qty      json.Number `json:"qty"`
		Lots     json.Number `json:"lots"`
		Sessions []siSession `json:"sessions"`
	} `json:"days"`
}

type siSession struct {
	ID          json.Number `json:"id"`
	DateString  string      `json:"dateString"`
	Auctioneer  string      `json:"auctioneer"`
	AvgPrice    json.Number `json:"avgPrice"`
	MaxPrice    json.Number `json:"maxPrice"`
	QtySold     json.Number `json:"qtySold"`
	Qty         json.Number `json:"qty"`
	Lots        json.Number `json:"lots"`
	Type        string      `json:"type"`
	CreatedDate *time.Time  `json:"createdDate"`
	UpdatedDate *time.Time  `json:"updatedDate"`
}

func decodeJSON(body []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	return d.Decode(v)
}

func (ss siSession) toSession(date string, rawIdx int) (Session, error) {
	out := Session{Date: date, Auctioneer: strings.TrimSpace(ss.Auctioneer), RawIndex: rawIdx,
		SourceCreatedAt: ss.CreatedDate, SourceUpdatedAt: ss.UpdatedDate}
	if ss.ID != "" {
		out.SourceRecordID = ss.ID.String()
	}
	var err error
	if out.AvgPrice, err = dec(ss.AvgPrice.String()); err != nil {
		return out, fmt.Errorf("avgPrice: %w", err)
	}
	if out.MaxPrice, err = dec(ss.MaxPrice.String()); err != nil {
		return out, fmt.Errorf("maxPrice: %w", err)
	}
	if out.QtySold, err = dec(ss.QtySold.String()); err != nil {
		return out, fmt.Errorf("qtySold: %w", err)
	}
	if out.QtyArrived, err = dec(ss.Qty.String()); err != nil {
		return out, fmt.Errorf("qty: %w", err)
	}
	lots, _ := ss.Lots.Int64()
	out.Lots = int(lots)
	if out.Auctioneer == "" {
		return out, fmt.Errorf("missing auctioneer")
	}
	return out, nil
}

// ParseSpicesinfoDaily normalises an /auction-history/daily body.
func ParseSpicesinfoDaily(body []byte, rawIdx int) ([]Day, error) {
	var payload siDaily
	if err := decodeJSON(body, &payload); err != nil {
		return nil, fmt.Errorf("decode daily: %w", err)
	}
	days := make([]Day, 0, len(payload.Days))
	for _, d := range payload.Days {
		if _, err := time.Parse(dateLayout, d.Date); err != nil {
			return nil, fmt.Errorf("invalid date %q", d.Date)
		}
		day := Day{Date: d.Date, RawIndex: rawIdx}
		var err error
		if day.AvgPrice, err = dec(d.AvgPrice.String()); err != nil {
			return nil, fmt.Errorf("%s avgPrice: %w", d.Date, err)
		}
		if day.MaxPrice, err = dec(d.MaxPrice.String()); err != nil {
			return nil, fmt.Errorf("%s maxPrice: %w", d.Date, err)
		}
		if day.QtySold, err = dec(d.QtySold.String()); err != nil {
			return nil, fmt.Errorf("%s qtySold: %w", d.Date, err)
		}
		if day.QtyArrived, err = dec(d.Qty.String()); err != nil {
			return nil, fmt.Errorf("%s qty: %w", d.Date, err)
		}
		lots, _ := d.Lots.Int64()
		day.Lots = int(lots)
		for _, ss := range d.Sessions {
			sess, err := ss.toSession(d.Date, rawIdx)
			if err != nil {
				return nil, fmt.Errorf("%s session: %w", d.Date, err)
			}
			day.Sessions = append(day.Sessions, sess)
		}
		days = append(days, day)
	}
	return days, nil
}

// ParseSpicesinfoSessions normalises an /auction-all page.
func ParseSpicesinfoSessions(body []byte, rawIdx int) ([]Session, error) {
	var rows []siSession
	if err := decodeJSON(body, &rows); err != nil {
		return nil, fmt.Errorf("decode auction-all: %w", err)
	}
	out := make([]Session, 0, len(rows))
	for _, r := range rows {
		if r.Type != "" && r.Type != "SMALL_CARDAMOM" {
			continue
		}
		t, err := time.Parse("02-Jan-2006", r.DateString)
		if err != nil {
			return nil, fmt.Errorf("invalid dateString %q", r.DateString)
		}
		sess, err := r.toSession(t.Format(dateLayout), rawIdx)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, nil
}

// FetchAuctions reads day totals for [from,to] and enriches sessions with source ids and timestamps.
func (s *Spicesinfo) FetchAuctions(ctx context.Context, from, to time.Time) (*Result, error) {
	res := &Result{}
	q := url.Values{"from": {from.Format(dateLayout)}, "to": {to.Format(dateLayout)}}
	raw := s.HTTP.Get(ctx, SpicesinfoName, s.BaseURL+"/auction-history/daily?"+q.Encode(), s.Headers)
	res.Raw = append(res.Raw, raw)
	if raw.Err != nil {
		return res, fmt.Errorf("spicesinfo daily: %w", raw.Err)
	}
	days, err := ParseSpicesinfoDaily(raw.Body, 0)
	if err != nil {
		return res, err
	}
	res.Covered = true

	// Session metadata (ids, publication and modification timestamps), newest first.
	var meta []Session
	fromStr := from.Format(dateLayout)
	for page := 0; page < s.MaxPages; page++ {
		r := s.HTTP.Get(ctx, SpicesinfoName, fmt.Sprintf("%s/auction-all/%d/%d", s.BaseURL, page, s.PageSize), s.Headers)
		res.Raw = append(res.Raw, r)
		if r.Err != nil {
			break // metadata is best effort; day totals are already in hand
		}
		rows, perr := ParseSpicesinfoSessions(r.Body, len(res.Raw)-1)
		if perr != nil || len(rows) == 0 {
			break
		}
		meta = append(meta, rows...)
		if rows[len(rows)-1].Date < fromStr {
			break
		}
	}
	res.Days = MergeSessionMeta(days, meta, from, to)
	return res, nil
}

// MergeSessionMeta copies ids/timestamps from per-session records onto day sessions and builds
// days that the session list has but the daily endpoint does not yet show.
func MergeSessionMeta(days []Day, meta []Session, from, to time.Time) []Day {
	byKey := map[string]Session{}
	byDate := map[string][]Session{}
	for _, m := range meta {
		if !inWindow(m.Date, from, to) {
			continue
		}
		byKey[m.Date+"|"+Key(m.Auctioneer)] = m
		byDate[m.Date] = append(byDate[m.Date], m)
	}
	seen := map[string]bool{}
	for i := range days {
		seen[days[i].Date] = true
		for j := range days[i].Sessions {
			sess := &days[i].Sessions[j]
			if m, ok := byKey[sess.Date+"|"+Key(sess.Auctioneer)]; ok {
				sess.SourceRecordID = m.SourceRecordID
				sess.SourceCreatedAt = m.SourceCreatedAt
				sess.SourceUpdatedAt = m.SourceUpdatedAt
			}
		}
	}
	for date, sessions := range byDate {
		if !seen[date] {
			days = append(days, AggregateDay(date, sessions, sessions[0].RawIndex))
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	return days
}

// AggregateDay builds day totals from sessions. The day average is the sold-quantity weighted
// average of session averages, rounded to 2 places like the sources publish.
func AggregateDay(date string, sessions []Session, rawIdx int) Day {
	day := Day{Date: date, Sessions: sessions, RawIndex: rawIdx}
	weighted := decimal.Zero
	var minP *decimal.Decimal
	for i, s := range sessions {
		day.QtyArrived = day.QtyArrived.Add(s.QtyArrived)
		day.QtySold = day.QtySold.Add(s.QtySold)
		day.Lots += s.Lots
		weighted = weighted.Add(s.AvgPrice.Mul(s.QtySold))
		if i == 0 || s.MaxPrice.GreaterThan(day.MaxPrice) {
			day.MaxPrice = s.MaxPrice
		}
		if s.MinPrice != nil && (minP == nil || s.MinPrice.LessThan(*minP)) {
			v := *s.MinPrice
			minP = &v
		}
	}
	day.MinPrice = minP
	if day.QtySold.IsPositive() {
		day.AvgPrice = weighted.DivRound(day.QtySold, 2)
	}
	return day
}
