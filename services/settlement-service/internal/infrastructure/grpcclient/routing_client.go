package grpcclient

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	pbRouting "payment-gateway/routing-service/proto"
	"payment-gateway/settlement-service/internal/domain"
)

// directionPayout is routing-service's name for paying money out.
const directionPayout = "PAYOUT"

type RoutingClient struct {
	client pbRouting.RoutingServiceClient
}

func NewRoutingClient(target string) (domain.RailRouter, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &RoutingClient{client: pbRouting.NewRoutingServiceClient(conn)}, nil
}

func (c *RoutingClient) ResolveRails(ctx context.Context, p *domain.Payout) (*domain.Rails, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.ResolveRails(ctx, &pbRouting.ResolveRailsRequest{
		Method: p.ProviderCode, Country: p.DestinationCountry, Currency: p.Currency,
		Direction: directionPayout, Amount: p.Amount, Environment: p.Environment,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound:
			return nil, fmt.Errorf("%w: %s", domain.ErrNoRail, status.Convert(err).Message())
		case codes.FailedPrecondition, codes.OutOfRange, codes.InvalidArgument:
			return nil, fmt.Errorf("%w: %s", domain.ErrRailRefused, status.Convert(err).Message())
		}
		return nil, fmt.Errorf("routing-service: %w", err)
	}
	if len(res.GetRails()) == 0 {
		return nil, fmt.Errorf("routing-service returned no rail")
	}
	out := &domain.Rails{Scheme: res.Scheme}
	for _, r := range res.Rails {
		out.Codes = append(out.Codes, r.Rail)
	}
	return out, nil
}

// RecordRailResult reports in the background: health must not slow a payout
// down or fail it.
func (c *RoutingClient) RecordRailResult(ctx context.Context, rail, environment string, ok bool, latency time.Duration) {
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := c.client.RecordRailResult(ctx, &pbRouting.RecordRailResultRequest{
			Rail: rail, Direction: directionPayout, Environment: environment, Ok: ok, LatencyMs: latency.Milliseconds(),
		}); err != nil {
			log.Printf("[ROUTING] result of rail %s not recorded: %v", rail, err)
		}
	}()
}
