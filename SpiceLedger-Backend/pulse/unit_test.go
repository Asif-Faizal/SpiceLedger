package pulse

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func dd(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func testCatalog() *Catalog {
	return &Catalog{ProductID: "prd_card", ProductName: "Cardamom", Found: true, Grades: map[string]ControlGrade{
		"grd_8mm":   {ID: "grd_8mm", ProductID: "prd_card", Name: "8mm Bold", Status: "active"},
		"grd_7mm":   {ID: "grd_7mm", ProductID: "prd_card", Name: "7mm", Status: "active"},
		"grd_old":   {ID: "grd_old", ProductID: "prd_card", Name: "Old", Status: "inactive"},
		"grd_other": {ID: "grd_other", ProductID: "prd_pepper", Name: "Grade A", Status: "active"},
	}}
}

func TestResolveExplicitMappingValidated(t *testing.T) {
	cat := testCatalog()
	maps := []Mapping{
		{ID: 1, Source: "*", ExternalGrade: "AGEB", ControlProductID: "prd_card", ControlGradeID: "grd_8mm", Active: true},
		{ID: 2, Source: "csv:a.csv", ExternalGrade: "AGEB", ControlProductID: "prd_card", ControlGradeID: "grd_7mm", Active: true},
		{ID: 3, Source: "*", ExternalGrade: "Wrong", ControlProductID: "prd_card", ControlGradeID: "grd_other", Active: true},
		{ID: 4, Source: "*", ExternalGrade: "Gone", ControlProductID: "prd_card", ControlGradeID: "grd_missing", Active: true},
		{ID: 5, Source: "*", ExternalGrade: "Dormant", ControlProductID: "prd_card", ControlGradeID: "grd_old", Active: true},
	}
	cases := []struct{ src, grade, status, gradeID string }{
		{"csv:b.csv", "ageb", MappingMapped, "grd_8mm"},     // '*' mapping, case-insensitive
		{"csv:a.csv", "AGEB", MappingMapped, "grd_7mm"},     // source-specific wins
		{"csv:a.csv", "Wrong", MappingInvalid, ""},          // product-grade mismatch
		{"csv:a.csv", "Gone", MappingInvalid, ""},           // grade not in Control
		{"csv:a.csv", "Dormant", MappingInvalid, ""},        // inactive grade
		{"csv:a.csv", "8mm Bold", MappingMapped, "grd_8mm"}, // exact name match
		{"csv:a.csv", "8mm", MappingUnmapped, ""},           // no guessing
		{"csv:a.csv", "Grade A", MappingUnmapped, ""},       // other product's grade never matched
	}
	for _, c := range cases {
		r := Resolve(cat, maps, c.src, c.grade, "")
		if r.Status != c.status || r.GradeID != c.gradeID {
			t.Errorf("%s/%s: got %+v want %s %s", c.src, c.grade, r, c.status, c.gradeID)
		}
	}
	if r := Resolve(&Catalog{Error: "down"}, maps, "x", "AGEB", ""); r.Status != MappingUnresolved {
		t.Errorf("catalog down: %+v", r)
	}
	if r := Resolve(&Catalog{Grades: map[string]ControlGrade{}}, nil, "x", "AGEB", ""); r.Status != MappingUnmapped {
		t.Errorf("no product: %+v", r)
	}
}

func TestFindProduct(t *testing.T) {
	ps := []ControlProduct{{ID: "1", Name: "Black Pepper", Status: "active"}, {ID: "2", Name: "Small Cardamom", Status: "active"}}
	if p, ok := FindProduct(ps, "Cardamom"); !ok || p.ID != "2" {
		t.Fatalf("got %+v %v", p, ok)
	}
	ps = append(ps, ControlProduct{ID: "3", Name: "Large Cardamom", Status: "active"})
	if _, ok := FindProduct(ps, "Cardamom"); ok {
		t.Fatal("ambiguous names must not match")
	}
	ps = append(ps, ControlProduct{ID: "4", Name: "cardamom", Status: "active"})
	if p, ok := FindProduct(ps, "Cardamom"); !ok || p.ID != "4" {
		t.Fatal("exact name must win")
	}
}

func TestWeightedAveragesExact(t *testing.T) {
	rows := []GradeRow{
		{Date: "2026-12-16", ProductID: "p", GradeID: "g1", Qty: dd("100.5"), Price: dd("3100.25")},
		{Date: "2026-12-16", ProductID: "p", GradeID: "g1", Qty: dd("49.5"), Price: dd("2999.75")},
		{Date: "2026-12-16", ProductID: "p", GradeID: "g1", Qty: dd("0"), Price: dd("9999")}, // unsold: ignored
		{Date: "2026-12-16", ProductID: "p", GradeID: "g2", Qty: dd("0.1"), Price: dd("0.1")},
		{Date: "2026-12-16", ProductID: "p", GradeID: "g2", Qty: dd("0.2"), Price: dd("0.2")},
	}
	out := WeightedAverages(rows)
	if len(out) != 2 {
		t.Fatalf("got %d", len(out))
	}
	// (3100.25*100.5 + 2999.75*49.5) / 150 = (311575.125 + 148487.625)/150 = 3067.085
	if !out[0].Price.Equal(dd("3067.085")) || !out[0].Qty.Equal(dd("150")) || out[0].Rows != 2 {
		t.Fatalf("g1 %+v", out[0])
	}
	// float64 would give 0.16666666666666669; exact decimal gives 0.1667 at scale 4
	if !out[1].Price.Equal(dd("0.1667")) {
		t.Fatalf("g2 %s", out[1].Price)
	}
}

func TestSchedulerUsesKolkataTimezone(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	cfg := &Config{MorningSync: "40 13 * * *", AfternoonSync: "25 18 * * *", RetrySync: "*/20 19-22 * * *",
		ReconciliationSync: "0 7 * * *", Loc: loc, Timezone: "Asia/Kolkata"}
	s, err := NewScheduler(context.Background(), &Syncer{Cfg: cfg}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	ref := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC) // 05:30 IST
	want := map[string]string{
		JobMorning:        "2026-12-17T13:40:00+05:30",
		JobAfternoon:      "2026-12-17T18:25:00+05:30",
		JobRetry:          "2026-12-17T19:00:00+05:30",
		JobReconciliation: "2026-12-17T07:00:00+05:30",
	}
	for name, id := range s.entries {
		next := s.cron.Entry(id).Schedule.Next(ref.In(loc))
		if got := next.Format(time.RFC3339); got != want[name] {
			t.Errorf("%s next = %s, want %s", name, got, want[name])
		}
	}
	// Morning 13:40 IST is 08:10 UTC
	if n := s.cron.Entry(s.entries[JobMorning]).Schedule.Next(ref.In(loc)).UTC(); n.Hour() != 8 || n.Minute() != 10 {
		t.Errorf("morning UTC = %s", n)
	}
	if len(s.Schedules()) != 4 {
		t.Fatal("expected 4 schedules")
	}
	cfg.RetrySync = "bogus"
	if _, err := NewScheduler(context.Background(), &Syncer{Cfg: cfg}, cfg); err == nil {
		t.Fatal("invalid cron must be rejected")
	}
}

func TestSummarizeDelays(t *testing.T) {
	mk := func(m int) Observation { return Observation{PublicationDelayMinutes: &m} }
	s := SummarizeDelays([]Observation{mk(800), mk(790), mk(830), {}})
	if s.Samples != 3 || *s.MedianMinutes != 800 || *s.MedianTimeOfDay != "13:20" || *s.SuggestedPoll != "13:15" {
		t.Fatalf("%+v", s)
	}
}

func TestParseHeaders(t *testing.T) {
	h := ParseHeaders("Origin: https://www.spicesinfo.in; Referer: https://www.spicesinfo.in/ ;bad")
	if h["Origin"] != "https://www.spicesinfo.in" || h["Referer"] != "https://www.spicesinfo.in/" || len(h) != 2 {
		t.Fatalf("%v", h)
	}
}
