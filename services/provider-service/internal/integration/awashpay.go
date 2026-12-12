package integration

import (
	"context"
	"log"

	"payment-gateway/provider-service/internal/domain"
)

// AwashPayAdapter: not integrated. Every LIVE call is refused instead of
// leaving payments pending forever.
type AwashPayAdapter struct{ noCallbacks }

func NewAwashPayAdapter() domain.ProviderAdapter { return &AwashPayAdapter{} }

func (a *AwashPayAdapter) Collect(ctx context.Context, req domain.CollectRequest) (domain.Result, error) {
	log.Printf("[AWASH PAY] refused payment %s: not integrated", req.Ref)
	return failed(domain.ErrProviderNotIntegrated)
}

func (a *AwashPayAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	return failed(domain.ErrProviderNotIntegrated)
}

func (a *AwashPayAdapter) Refund(ctx context.Context, req domain.RefundRequest) (domain.Result, error) {
	return failed(domain.ErrProviderNotIntegrated)
}

func (a *AwashPayAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	return unknown(domain.ErrProviderNotIntegrated)
}

func (a *AwashPayAdapter) Capabilities() domain.Capabilities { return domain.Capabilities{} }
