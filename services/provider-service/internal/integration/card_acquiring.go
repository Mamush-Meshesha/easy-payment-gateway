package integration

import (
	"context"
	"log"

	"payment-gateway/provider-service/internal/domain"
)

// CardAcquiringAdapter is a placeholder for a card acquirer (Visa, Mastercard,
// EthSwitch). No acquirer is integrated yet, so every LIVE call is refused:
// returning SUCCESS here would credit merchants for money that never moved.
// TEST payments never reach this adapter (provider service uses the mock).
type CardAcquiringAdapter struct {
	noCallbacks
	acquirerName string
}

func NewCardAcquiringAdapter(acquirerName string) domain.ProviderAdapter {
	return &CardAcquiringAdapter{acquirerName: acquirerName}
}

func (a *CardAcquiringAdapter) Collect(ctx context.Context, req domain.CollectRequest) (domain.Result, error) {
	log.Printf("[%s] refused card payment %s: acquirer not integrated", a.acquirerName, req.Ref)
	return failed(domain.ErrProviderNotIntegrated)
}

func (a *CardAcquiringAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	return failed(domain.ErrProviderNotIntegrated)
}

func (a *CardAcquiringAdapter) Refund(ctx context.Context, req domain.RefundRequest) (domain.Result, error) {
	log.Printf("[%s] refused card refund %s: acquirer not integrated", a.acquirerName, req.Ref)
	return failed(domain.ErrProviderNotIntegrated)
}

func (a *CardAcquiringAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	return unknown(domain.ErrProviderNotIntegrated)
}

func (a *CardAcquiringAdapter) Capabilities() domain.Capabilities { return domain.Capabilities{} }
