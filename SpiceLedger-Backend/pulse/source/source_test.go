package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestParseSpicesinfoDaily(t *testing.T) {
	days, err := ParseSpicesinfoDaily(mustRead(t, "spicesinfo_daily.json"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 6 {
		t.Fatalf("days = %d, want 6 (no auction on 2026-12-13)", len(days))
	}
	first := days[0]
	if first.Date != "2026-12-10" || !first.AvgPrice.Equal(d("2681.89")) || !first.QtySold.Equal(d("126160.4")) || first.Lots != 440 {
		t.Fatalf("unexpected first day %+v", first)
	}
	if len(first.Sessions) != 2 || first.Sessions[0].Auctioneer == "" || !first.Sessions[1].MaxPrice.Equal(d("3519")) {
		t.Fatalf("unexpected sessions %+v", first.Sessions)
	}
	if first.MinPrice != nil {
		t.Fatal("spicesinfo daily has no minimum price")
	}
}

func TestParseSpicesinfoDailyRejectsBadNumbers(t *testing.T) {
	if _, err := ParseSpicesinfoDaily([]byte(`{"days":[{"date":"2026-12-10","avgPrice":"x","maxPrice":1,"qtySold":1,"qty":1,"lots":1}]}`), 0); err == nil {
		t.Fatal("expected error for non-numeric price")
	}
	if _, err := ParseSpicesinfoDaily([]byte(`not json`), 0); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestParseSpicesinfoSessionsAndMerge(t *testing.T) {
	meta, err := ParseSpicesinfoSessions(mustRead(t, "spicesinfo_auction_all.json"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta) == 0 || meta[0].SourceRecordID == "" || meta[0].SourceCreatedAt == nil {
		t.Fatalf("expected ids and timestamps, got %+v", meta)
	}
	days, _ := ParseSpicesinfoDaily(mustRead(t, "spicesinfo_daily.json"), 0)
	from, _ := time.Parse(dateLayout, "2026-12-10")
	to, _ := time.Parse(dateLayout, "2026-12-16")
	merged := MergeSessionMeta(days, meta, from, to)
	last := merged[len(merged)-1]
	if last.Date != "2026-12-16" {
		t.Fatalf("last day %s", last.Date)
	}
	for _, s := range last.Sessions {
		if s.SourceRecordID == "" || s.SourceCreatedAt == nil {
			t.Fatalf("session not enriched: %+v", s)
		}
	}
}

func TestParseSpicesBoard(t *testing.T) {
	rows, err := ParseSpicesBoard(mustRead(t, "spicesboard_page1.html"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 10 {
		t.Fatalf("rows = %d, want 10", len(rows))
	}
	r := rows[0]
	if r.Date != "2026-12-16" || r.Lots != 179 || r.MinPrice == nil || !r.MinPrice.Equal(d("2056")) || !r.AvgPrice.Equal(d("2548.3")) {
		t.Fatalf("unexpected row %+v", r)
	}
	if rows[1].Auctioneer != "SUGANDHAGIRI SPICES PROMOTERS&TRADERS Pvt Ltd" {
		t.Fatalf("html entities/whitespace not normalised: %q", rows[1].Auctioneer)
	}
}

func TestAggregateDayWeightedExact(t *testing.T) {
	min1, min2 := d("2056"), d("2229")
	day := AggregateDay("2026-12-16", []Session{
		{QtySold: d("43140.1"), QtyArrived: d("43796.3"), AvgPrice: d("2548.3"), MaxPrice: d("2928"), MinPrice: &min1, Lots: 179},
		{QtySold: d("62244.9"), QtyArrived: d("62244.9"), AvgPrice: d("2546.57"), MaxPrice: d("3470"), MinPrice: &min2, Lots: 185},
	}, 0)
	// (2548.3*43140.1 + 2546.57*62244.9) / 105385 = 2547.278... → 2547.28 (matches the source day average)
	if !day.AvgPrice.Equal(d("2547.28")) || !day.MaxPrice.Equal(d("3470")) || !day.MinPrice.Equal(d("2056")) ||
		!day.QtySold.Equal(d("105385")) || day.Lots != 364 {
		t.Fatalf("unexpected aggregate %+v", day)
	}
}

func TestParseGradeCSV(t *testing.T) {
	body := []byte("date,auctioneer,grade,size,quantity_sold,price,min_price,max_price,lots\n" +
		"2026-12-16,A,8mm Bold,8mm,100.5,3100.25,3000,3200,4\n" +
		"2026-12-16,B,7mm,,50,2800,,,\n")
	rows, err := ParseGradeCSV(body, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || !rows[0].Price.Equal(d("3100.25")) || rows[0].MinPrice == nil || rows[1].MinPrice != nil || rows[0].Lots != 4 {
		t.Fatalf("unexpected rows %+v", rows)
	}
	if _, err := ParseGradeCSV([]byte("date,grade,price\n"), 0); err == nil {
		t.Fatal("missing quantity_sold column must fail")
	}
	if _, err := ParseGradeCSV([]byte("date,grade,quantity_sold,price\n2026-12-16,X,10,-5\n"), 0); err == nil {
		t.Fatal("negative price must fail")
	}
}

func TestHTTPClientRetriesWithBackoff(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`ok`))
	}))
	defer srv.Close()
	c := NewHTTPClient(time.Second, 3)
	c.Backoff = 5 * time.Millisecond
	raw := c.Get(context.Background(), "t", srv.URL, nil)
	if raw.Err != nil || raw.Status != 200 || string(raw.Body) != "ok" || calls.Load() != 3 {
		t.Fatalf("raw=%+v calls=%d", raw, calls.Load())
	}

	calls.Store(-100)
	c.Retries = 1
	raw = c.Get(context.Background(), "t", srv.URL, nil)
	if raw.Err == nil || raw.Status != 503 || calls.Load() != -98 {
		t.Fatalf("expected failure after 2 attempts, raw=%+v calls=%d", raw, calls.Load())
	}
}

func TestHTTPClientHonoursContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	c := NewHTTPClient(time.Second, 5)
	c.Backoff = time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	raw := c.Get(ctx, "t", srv.URL, nil)
	if raw.Err == nil || time.Since(start) > 900*time.Millisecond {
		t.Fatalf("context not honoured: %+v after %s", raw, time.Since(start))
	}
}

func TestSpicesinfoFetchAuctions(t *testing.T) {
	daily, all := mustRead(t, "spicesinfo_daily.json"), mustRead(t, "spicesinfo_auction_all.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/auction-history/daily":
			if r.URL.Query().Get("from") != "2026-12-10" || r.URL.Query().Get("to") != "2026-12-16" {
				t.Errorf("bad query %s", r.URL.RawQuery)
			}
			_, _ = w.Write(daily)
		case r.URL.Path == "/auction-all/0/50":
			_, _ = w.Write(all)
		default:
			_, _ = w.Write([]byte("[]"))
		}
	}))
	defer srv.Close()
	s := NewSpicesinfo(srv.URL, NewHTTPClient(time.Second, 0), nil)
	from, _ := time.Parse(dateLayout, "2026-12-10")
	to, _ := time.Parse(dateLayout, "2026-12-16")
	res, err := s.FetchAuctions(context.Background(), from, to)
	if err != nil || !res.Covered || len(res.Days) != 6 || len(res.Raw) < 2 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if len(res.Grades) != 0 {
		t.Fatal("spicesinfo must never produce grade prices")
	}
}
