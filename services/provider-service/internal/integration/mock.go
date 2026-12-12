package integration

import (
	"context"
	"log"

	"payment-gateway/provider-service/internal/domain"
)

// MockProviderAdapter serves TEST payments only (the registry never gives it
// LIVE traffic). Every operation succeeds immediately.
type MockProviderAdapter struct{ noCallbacks }

func NewMockProviderAdapter() domain.ProviderAdapter {
	return &MockProviderAdapter{}
}

func mockOK(op, ref string) (domain.Result, error) {
	log.Printf("[MOCK PROVIDER] %s %s", op, ref)
	return domain.Result{Status: domain.StatusSuccess, ExternalRef: "mock-" + ref}, nil
}

func (a *MockProviderAdapter) Collect(ctx context.Context, req domain.CollectRequest) (domain.Result, error) {
	return mockOK("collect", req.Ref)
}

func (a *MockProviderAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	return mockOK("payout", req.Ref)
}

func (a *MockProviderAdapter) Refund(ctx context.Context, req domain.RefundRequest) (domain.Result, error) {
	return mockOK("refund", req.Ref)
}

func (a *MockProviderAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	return mockOK("query", req.Ref)
}

func (a *MockProviderAdapter) Capabilities() domain.Capabilities {
	return domain.Capabilities{Operations: []string{domain.OpCollect, domain.OpPayout, domain.OpRefund, domain.OpQuery}}
}
