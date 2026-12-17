package control

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/metadata"

	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
	"github.com/Asif-Faizal/SpiceLedger-Backend/util"
)

func TestValidatePriceUpsert(t *testing.T) {
	ok := &pb.DailyPriceUpsert{ProductId: "p", GradeId: "g", Date: "2026-12-16", Price: "3067.085"}
	in, err := ValidatePriceUpsert(ok)
	if err != nil || in.Price.String() != "3067.09" {
		t.Fatalf("got %v %v", in, err)
	}
	bad := []*pb.DailyPriceUpsert{
		{GradeId: "g", Date: "2026-12-16", Price: "1"},
		{ProductId: "p", GradeId: "g", Date: "16-12-2026", Price: "1"},
		{ProductId: "p", GradeId: "g", Date: "2026-12-16", Price: "abc"},
		{ProductId: "p", GradeId: "g", Date: "2026-12-16", Price: "0"},
		{ProductId: "p", GradeId: "g", Date: "2026-12-16", Price: "-5"},
		{ProductId: "p", GradeId: "g", Date: "2026-12-16", Price: "100000000"},
	}
	for _, b := range bad {
		if _, err := ValidatePriceUpsert(b); err == nil {
			t.Errorf("expected rejection for %+v", b)
		}
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func controlTestDB(t *testing.T) *sql.DB {
	name := "spice_ledger_control_test"
	base := fmt.Sprintf("%s:%s@tcp(%s:%s)/", getenv("SPICE_TEST_DB_USER", "root"), getenv("SPICE_TEST_DB_PASSWORD", "1234"),
		getenv("SPICE_TEST_DB_HOST", "127.0.0.1"), getenv("SPICE_TEST_DB_PORT", "3306"))
	server, err := sql.Open("mysql", base)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.PingContext(ctx); err != nil {
		t.Skipf("mysql not available: %v", err)
	}
	_, _ = server.Exec("DROP DATABASE IF EXISTS " + name)
	if _, err := server.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestUpsertDailyPriceValidatesMasterDataAndIsIdempotent(t *testing.T) {
	db := controlTestDB(t)
	repo := &MysqlRepository{db: db, logger: util.NewLogger("error")}
	ctx := context.Background()
	snapshot := func() string {
		var p, g string
		if err := db.QueryRow(`SELECT CONCAT(COUNT(*),'/',SHA2(GROUP_CONCAT(id,name,category,COALESCE(description,''),status ORDER BY id),256)) FROM products`).Scan(&p); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT CONCAT(COUNT(*),'/',SHA2(GROUP_CONCAT(id,product_id,name,COALESCE(description,''),status ORDER BY id),256)) FROM grade`).Scan(&g); err != nil {
			t.Fatal(err)
		}
		return p + "|" + g
	}
	before := snapshot()
	date, _ := time.Parse("2006-01-02", "2025-01-06")
	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	up := func(product, grade, price string) *PriceUpsertResult {
		r, err := repo.UpsertDailyPrice(ctx, &PriceUpsert{ProductID: product, GradeID: grade, Date: date, Price: decimal.RequireFromString(price)}, now)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := up("prd_pepper_000000000000001", "grd_pepper_a_00000000000001", "250.50"); r.Status != UpsertInserted {
		t.Fatalf("insert: %+v", r)
	}
	if r := up("prd_pepper_000000000000001", "grd_pepper_a_00000000000001", "250.50"); r.Status != UpsertUnchanged {
		t.Fatalf("idempotent: %+v", r)
	}
	if r := up("prd_pepper_000000000000001", "grd_pepper_a_00000000000001", "251.25"); r.Status != UpsertUpdated {
		t.Fatalf("update: %+v", r)
	}
	if r := up("prd_turmeric_00000000000001", "grd_pepper_a_00000000000001", "1"); r.Status != UpsertRejected {
		t.Fatalf("wrong product accepted: %+v", r)
	}
	if r := up("prd_pepper_000000000000001", "grd_missing_000000000000001", "1"); r.Status != UpsertRejected {
		t.Fatalf("missing grade accepted: %+v", r)
	}
	var n int
	var price string
	_ = db.QueryRow(`SELECT COUNT(*), MAX(price) FROM daily_price WHERE grade_id='grd_pepper_a_00000000000001' AND date='2025-01-06'`).Scan(&n, &price)
	if n != 1 || price != "251.25" {
		t.Fatalf("daily_price rows=%d price=%s", n, price)
	}
	if after := snapshot(); after != before {
		t.Fatalf("master data changed: %s → %s", before, after)
	}
}

func TestPricePublisherAuthorization(t *testing.T) {
	s := &GrpcServer{config: &util.Config{PulseServiceToken: "svc-secret"}}
	md := func(kv ...string) context.Context {
		return metadataCtx(kv...)
	}
	admin := context.WithValue(context.Background(), util.IsAdminKey, true)
	if err := s.checkPricePublisher(admin); err != nil {
		t.Fatalf("admin denied: %v", err)
	}
	if err := s.checkPricePublisher(md(ServiceTokenHeader, "svc-secret")); err != nil {
		t.Fatalf("service token denied: %v", err)
	}
	basicOnly := context.WithValue(md(ServiceTokenHeader, "wrong"), util.IsAuthenticatedKey, true)
	if err := s.checkPricePublisher(basicOnly); err == nil {
		t.Fatal("wrong token / basic auth must be denied")
	}
	merchant := context.WithValue(context.Background(), util.IsMerchantKey, true)
	if err := s.checkPricePublisher(merchant); err == nil {
		t.Fatal("merchant must be denied")
	}
	s.config.PulseServiceToken = ""
	if err := s.checkPricePublisher(md(ServiceTokenHeader, "")); err == nil {
		t.Fatal("empty configured token must disable service access")
	}
}

func metadataCtx(kv ...string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(kv...))
}
