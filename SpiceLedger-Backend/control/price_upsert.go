package control

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/segmentio/ksuid"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
)

// ServiceTokenHeader carries the internal service credential used by Pulse for price publishing.
const ServiceTokenHeader = "x-service-token"

// MaxUpsertBatch bounds one UpsertDailyPrices call.
const MaxUpsertBatch = 500

// daily_price.price is DECIMAL(10,2): at most 8 integer digits.
var maxDailyPrice = decimal.New(1, 8)

// Upsert statuses returned per item.
const (
	UpsertInserted  = "inserted"
	UpsertUpdated   = "updated"
	UpsertUnchanged = "unchanged"
	UpsertRejected  = "rejected"
)

// PriceUpsert is one validated request item.
type PriceUpsert struct {
	ProductID string
	GradeID   string
	Date      time.Time
	Price     decimal.Decimal
	Source    string
}

// PriceUpsertResult is the outcome for one item.
type PriceUpsertResult struct {
	Status string
	Price  decimal.Decimal
	Err    string
}

// ValidatePriceUpsert parses and normalises one request item without touching the database.
// Prices are rounded half-up to the 2 decimal places daily_price stores.
func ValidatePriceUpsert(item *pb.DailyPriceUpsert) (*PriceUpsert, error) {
	if item.GetProductId() == "" || item.GetGradeId() == "" {
		return nil, errors.New("product_id and grade_id are required")
	}
	date, err := time.Parse("2006-01-02", item.GetDate())
	if err != nil {
		return nil, fmt.Errorf("invalid date %q", item.GetDate())
	}
	price, err := decimal.NewFromString(item.GetPrice())
	if err != nil {
		return nil, fmt.Errorf("invalid price %q", item.GetPrice())
	}
	price = price.Round(2)
	if !price.IsPositive() {
		return nil, errors.New("price must be positive")
	}
	if price.GreaterThanOrEqual(maxDailyPrice) {
		return nil, errors.New("price exceeds daily_price precision")
	}
	return &PriceUpsert{ProductID: item.GetProductId(), GradeID: item.GetGradeId(), Date: date, Price: price, Source: item.GetSource()}, nil
}

// UpsertDailyPrice validates the product-grade relationship against existing master data and
// UPSERTs daily_price. It never creates or modifies products or grades.
func (repository *MysqlRepository) UpsertDailyPrice(ctx context.Context, in *PriceUpsert, now time.Time) (*PriceUpsertResult, error) {
	tx, err := repository.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var productID, gradeStatus, productStatus string
	err = tx.QueryRowContext(ctx,
		`SELECT g.product_id, g.status, p.status FROM grade g JOIN products p ON p.id = g.product_id WHERE g.id = ?`,
		in.GradeID).Scan(&productID, &gradeStatus, &productStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return &PriceUpsertResult{Status: UpsertRejected, Err: "grade not found"}, nil
	}
	if err != nil {
		return nil, err
	}
	if productID != in.ProductID {
		return &PriceUpsertResult{Status: UpsertRejected, Err: "grade does not belong to product"}, nil
	}
	if gradeStatus != "active" || productStatus != "active" {
		return &PriceUpsertResult{Status: UpsertRejected, Err: "product or grade is inactive"}, nil
	}

	date := in.Date.Format("2006-01-02")
	var existing string
	err = tx.QueryRowContext(ctx,
		`SELECT price FROM daily_price WHERE product_id = ? AND grade_id = ? AND date = ? FOR UPDATE`,
		in.ProductID, in.GradeID, date).Scan(&existing)
	result := &PriceUpsertResult{Price: in.Price}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		result.Status = UpsertInserted
	case err != nil:
		return nil, err
	default:
		current, perr := decimal.NewFromString(existing)
		if perr == nil && current.Equal(in.Price) {
			result.Status = UpsertUnchanged
			return result, tx.Commit()
		}
		result.Status = UpsertUpdated
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO daily_price (id, product_id, grade_id, price, date, time) VALUES (?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE price = VALUES(price), time = VALUES(time)`,
		ksuid.New().String(), in.ProductID, in.GradeID, in.Price.StringFixed(2), date, now.Format("15:04:05"))
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

// priceUpserter is implemented by MysqlRepository.
type priceUpserter interface {
	UpsertDailyPrice(ctx context.Context, in *PriceUpsert, now time.Time) (*PriceUpsertResult, error)
}

func (server *GrpcServer) checkPricePublisher(ctx context.Context) error {
	if server.checkAdmin(ctx) == nil {
		return nil
	}
	expected := server.config.PulseServiceToken
	if expected == "" {
		return status.Error(codes.PermissionDenied, "admin or service access required")
	}
	md, _ := metadata.FromIncomingContext(ctx)
	got := md.Get(ServiceTokenHeader)
	if len(got) == 1 && subtle.ConstantTimeCompare([]byte(got[0]), []byte(expected)) == 1 {
		return nil
	}
	return status.Error(codes.PermissionDenied, "admin or service access required")
}

// UpsertDailyPrices validates and UPSERTs daily prices for existing products and grades.
func (server *GrpcServer) UpsertDailyPrices(ctx context.Context, request *pb.UpsertDailyPricesRequest) (*pb.UpsertDailyPricesResponse, error) {
	if err := server.checkPricePublisher(ctx); err != nil {
		return nil, err
	}
	if len(request.GetPrices()) > MaxUpsertBatch {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d prices per call", MaxUpsertBatch)
	}
	accountService, ok := server.accountService.(*AccountService)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "price upsert unavailable")
	}
	repo, ok := accountService.repository.(priceUpserter)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "price upsert unavailable")
	}

	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	results := make([]*pb.DailyPriceUpsertResult, 0, len(request.GetPrices()))
	for _, item := range request.GetPrices() {
		res := &pb.DailyPriceUpsertResult{ProductId: item.GetProductId(), GradeId: item.GetGradeId(), Date: item.GetDate(), Price: item.GetPrice()}
		in, verr := ValidatePriceUpsert(item)
		if verr != nil {
			res.Status, res.Error = UpsertRejected, verr.Error()
			results = append(results, res)
			continue
		}
		out, uerr := repo.UpsertDailyPrice(ctx, in, now)
		if uerr != nil {
			server.logger.Database().Error().Err(uerr).Str("grade_id", in.GradeID).Msg("daily price upsert failed")
			return nil, status.Error(codes.Internal, "daily price upsert failed")
		}
		res.Status, res.Error = out.Status, out.Err
		if out.Status != UpsertRejected {
			res.Price = out.Price.StringFixed(2)
		}
		server.logger.Service().Info().Str("grade_id", in.GradeID).Str("date", item.GetDate()).
			Str("price", res.Price).Str("status", res.Status).Str("source", in.Source).Msg("daily price upsert")
		results = append(results, res)
	}
	return &pb.UpsertDailyPricesResponse{Results: results}, nil
}
