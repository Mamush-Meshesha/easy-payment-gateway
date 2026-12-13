package grpcclient

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	pbFx "payment-gateway/fx-service/proto"
	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/payment-service/internal/domain"
)

type FXClientImpl struct {
	client pbFx.FxServiceClient
}

func NewFXClient(target string) (domain.FXClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &FXClientImpl{client: pbFx.NewFxServiceClient(conn)}, nil
}

func (c *FXClientImpl) LockRate(ctx context.Context, req domain.FXRequest) (*domain.FXQuote, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	official := make([]*pbFx.OfficialRate, 0, len(req.Official))
	for _, o := range req.Official {
		official = append(official, &pbFx.OfficialRate{Currency: o.Currency, Source: o.Source})
	}
	res, err := c.client.LockExchangeRate(ctx, &pbFx.LockExchangeRateRequest{
		OfficialRates: official,
		CorridorId:    req.CorridorID, Environment: strings.ToUpper(req.Environment),
		SourceCurrency: req.Source, TargetCurrency: req.Target, Amount: req.Amount, TargetAmount: req.Receive,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrFXQuote, err)
	}
	if len(res.OfficialRates) != len(req.Official) {
		return nil, fmt.Errorf("%w: the official rate is missing", domain.ErrFXQuote)
	}
	if req.Receive > 0 && (res.Amount <= 0 || res.ConvertedAmount < req.Receive) || req.Receive == 0 && res.Amount != 0 && res.Amount != req.Amount {
		return nil, fmt.Errorf("%w: fx-service priced another amount", domain.ErrFXQuote)
	}
	shown := make([]domain.OfficialRate, 0, len(res.OfficialRates))
	for _, o := range res.OfficialRates {
		shown = append(shown, domain.OfficialRate{Currency: o.Currency, Source: o.Source, Rate: o.Rate})
	}
	return &domain.FXQuote{
		LockID: res.LockId, SourceCurrency: strings.ToUpper(req.Source), TargetCurrency: strings.ToUpper(req.Target), Amount: max(res.Amount, req.Amount),
		Rate: res.RateDecimal, ConvertedAmount: res.ConvertedAmount, SpreadCost: res.SpreadCost,
		ExpiresAt: time.Unix(res.ExpiresAt, 0).UTC(), Pivot: res.Pivot, OfficialRates: shown,
	}, nil
}

func (c *FXClientImpl) ConsumeLock(ctx context.Context, lockID, corridorID, src, tgt string, amount int64, paymentID uuid.UUID) (*domain.FXQuote, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.ConsumeExchangeRateLock(ctx, &pbFx.ConsumeExchangeRateLockRequest{
		LockId: lockID, CorridorId: corridorID, SourceCurrency: src, TargetCurrency: tgt, Amount: amount, Reference: paymentID.String(),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrFXQuote, err)
	}
	return &domain.FXQuote{
		LockID: lockID, SourceCurrency: strings.ToUpper(src), TargetCurrency: strings.ToUpper(tgt), Amount: amount,
		Rate: res.RateDecimal, ConvertedAmount: res.ConvertedAmount, SpreadCost: res.SpreadCost,
	}, nil
}
