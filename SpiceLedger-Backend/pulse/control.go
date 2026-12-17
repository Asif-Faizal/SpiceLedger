package pulse

import (
	"context"
	"encoding/base64"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"github.com/Asif-Faizal/SpiceLedger-Backend/control"
	pb "github.com/Asif-Faizal/SpiceLedger-Backend/control/pb"
)

// ControlProduct is an existing Control product.
type ControlProduct struct {
	ID     string
	Name   string
	Status string
}

// ControlAPI is the subset of Control Pulse uses: two existing read RPCs and UpsertDailyPrices.
type ControlAPI interface {
	ListProducts(ctx context.Context) ([]ControlProduct, error)
	ListGrades(ctx context.Context, productID string) ([]ControlGrade, error)
	UpsertDailyPrices(ctx context.Context, items []*pb.DailyPriceUpsert) ([]*pb.DailyPriceUpsertResult, error)
}

// GRPCControl talks to Control over gRPC on the private network.
type GRPCControl struct {
	conn         *grpc.ClientConn
	client       pb.ControlServiceClient
	basic        string
	serviceToken string
	timeout      time.Duration
}

// NewGRPCControl dials Control. Reads use the internal Basic credential (existing convention);
// writes use the dedicated service token checked by UpsertDailyPrices.
func NewGRPCControl(url, basicUser, basicPass, serviceToken string) (*GRPCControl, error) {
	conn, err := grpc.NewClient(url, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &GRPCControl{
		conn:         conn,
		client:       pb.NewControlServiceClient(conn),
		basic:        "Basic " + base64.StdEncoding.EncodeToString([]byte(basicUser+":"+basicPass)),
		serviceToken: serviceToken,
		timeout:      15 * time.Second,
	}, nil
}

func (c *GRPCControl) Close() error { return c.conn.Close() }

func (c *GRPCControl) readCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	return metadata.AppendToOutgoingContext(ctx, "authorization", c.basic), cancel
}

func (c *GRPCControl) ListProducts(ctx context.Context) ([]ControlProduct, error) {
	var out []ControlProduct
	const take = 200
	for skip := uint32(0); ; skip += take {
		cctx, cancel := c.readCtx(ctx)
		resp, err := c.client.ListProducts(cctx, &pb.ListProductsRequest{Skip: skip, Take: take})
		cancel()
		if err != nil {
			return nil, err
		}
		for _, p := range resp.GetProducts() {
			out = append(out, ControlProduct{ID: p.GetId(), Name: p.GetName(), Status: p.GetStatus()})
		}
		if len(resp.GetProducts()) < take {
			return out, nil
		}
	}
}

func (c *GRPCControl) ListGrades(ctx context.Context, productID string) ([]ControlGrade, error) {
	var out []ControlGrade
	const take = 200
	for skip := uint32(0); ; skip += take {
		cctx, cancel := c.readCtx(ctx)
		resp, err := c.client.ListGradesByProductId(cctx, &pb.ListGradesByProductIdRequest{ProductId: productID, Skip: skip, Take: take})
		cancel()
		if err != nil {
			return nil, err
		}
		for _, g := range resp.GetGrades() {
			out = append(out, ControlGrade{ID: g.GetId(), ProductID: g.GetProductId(), Name: g.GetName(), Status: g.GetStatus()})
		}
		if len(resp.GetGrades()) < take {
			return out, nil
		}
	}
}

func (c *GRPCControl) UpsertDailyPrices(ctx context.Context, items []*pb.DailyPriceUpsert) ([]*pb.DailyPriceUpsertResult, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, control.ServiceTokenHeader, c.serviceToken)
	resp, err := c.client.UpsertDailyPrices(ctx, &pb.UpsertDailyPricesRequest{Prices: items})
	if err != nil {
		return nil, err
	}
	return resp.GetResults(), nil
}
