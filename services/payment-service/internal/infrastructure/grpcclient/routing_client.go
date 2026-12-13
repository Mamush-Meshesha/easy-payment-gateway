package grpcclient

import (
	"context"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/payment-service/internal/domain"
	pbRouting "payment-gateway/routing-service/proto"
)

// directionCollect is routing-service's name for taking money from a payer.
const directionCollect = "COLLECT"

type RoutingClientImpl struct {
	client pbRouting.RoutingServiceClient
}

func NewRoutingClient(target string) (domain.RoutingClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &RoutingClientImpl{client: pbRouting.NewRoutingServiceClient(conn)}, nil
}

func (c *RoutingClientImpl) ResolveCorridor(ctx context.Context, req domain.CorridorRequest) (*domain.Corridor, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.ResolveCorridor(ctx, &pbRouting.ResolveCorridorRequest{
		MerchantId: req.MerchantID.String(), PaymentId: req.PaymentID.String(), PayerCountry: req.PayerCountry,
		SourceCurrency: req.SourceCurrency, SettlementCurrency: req.SettlementCurrency, Amount: req.Amount,
		Environment: req.Environment, KycTier: req.KycTier, CheckOnly: req.CheckOnly,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.NotFound, codes.PermissionDenied, codes.FailedPrecondition, codes.OutOfRange, codes.InvalidArgument:
			return nil, fmt.Errorf("%w: %s", domain.ErrNoCorridor, status.Convert(err).Message())
		}
		return nil, fmt.Errorf("routing-service: %w", err)
	}
	cor := res.GetCorridor()
	if cor == nil || cor.CollectProvider == "" {
		return nil, fmt.Errorf("%w: routing-service returned no collection provider", domain.ErrNoCorridor)
	}
	official := make([]domain.OfficialRate, 0, len(res.OfficialRates))
	for _, o := range res.OfficialRates {
		official = append(official, domain.OfficialRate{Currency: o.Currency, Source: o.Source})
	}
	return &domain.Corridor{OfficialRates: official, ID: cor.Id, CollectProvider: cor.CollectProvider, PayoutProvider: cor.PayoutProvider,
		CollectTimeoutMin: cor.CollectTimeoutMin, PayoutTimeoutMin: cor.PayoutTimeoutMin, PayoutRetries: cor.PayoutRetries, ReturnAfterMin: cor.ReturnAfterMin}, nil
}

func (c *RoutingClientImpl) PayerOptions(ctx context.Context, req domain.PayerOptionsRequest) ([]domain.PayerOption, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.ListPayerOptions(ctx, &pbRouting.ListPayerOptionsRequest{
		MerchantId: req.MerchantID.String(), HomeCountry: req.HomeCountry, Currency: req.Currency, Environment: req.Environment, KycTier: req.KycTier,
	})
	if err != nil {
		return nil, fmt.Errorf("routing-service: %w", err)
	}
	var out []domain.PayerOption
	for _, o := range res.Options {
		row := domain.PayerOption{Country: o.Country, Name: o.CountryName, Currency: o.Currency, Languages: o.Languages, Corridor: o.CorridorId}
		for _, m := range o.Methods {
			row.Methods = append(row.Methods, domain.PayerMethod{Code: m.Code, Scheme: m.Code, Name: m.Name, Type: m.Type, Rails: m.Rails})
		}
		out = append(out, row)
	}
	return out, nil
}

func (c *RoutingClientImpl) ResolveRails(ctx context.Context, req domain.RailRequest) (*domain.Rails, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.ResolveRails(ctx, &pbRouting.ResolveRailsRequest{
		Method: req.Method, ProviderId: req.ProviderID, Country: req.Country, Currency: req.Currency,
		Direction: directionCollect, Amount: req.Amount, Environment: req.Environment,
	})
	if err != nil {
		switch status.Code(err) {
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

// RecordRailResult reports in the background: health must not slow a payment
// down or fail it.
func (c *RoutingClientImpl) RecordRailResult(ctx context.Context, r domain.RailResult) {
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := c.client.RecordRailResult(ctx, &pbRouting.RecordRailResultRequest{
			Rail: r.Rail, Direction: directionCollect, Environment: r.Environment, Ok: r.OK, LatencyMs: r.Latency.Milliseconds(),
		}); err != nil {
			log.Printf("[ROUTING] result of rail %s not recorded: %v", r.Rail, err)
		}
	}()
}
