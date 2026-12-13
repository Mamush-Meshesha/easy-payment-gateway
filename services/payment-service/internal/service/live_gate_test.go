package service

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/payment-service/internal/domain"

	"github.com/google/uuid"
)

// verifiedMerchant reports whether its business passed KYC.
type verifiedMerchant struct {
	MockMerchantClient
	live bool
}

func (m *verifiedMerchant) GetMerchantProfile(ctx context.Context, id uuid.UUID) (*domain.MerchantProfile, error) {
	return &domain.MerchantProfile{ID: id, LegalName: "Mock Merchant", Status: "ACTIVE", LiveEnabled: m.live}, nil
}

func TestPublicQR_LiveNeedsVerifiedBusiness(t *testing.T) {
	for _, c := range []struct {
		env     string
		live    bool
		allowed bool
	}{
		{"LIVE", false, false},
		{"LIVE", true, true},
		{"TEST", false, true},
	} {
		orch := NewPaymentOrchestrator(&MockPaymentRepo{}, &verifiedMerchant{live: c.live}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())
		orch.(*PaymentOrchestratorImpl).publicEnv = c.env

		_, err := orch.GetPublicMerchantProfile(context.Background(), uuid.New())
		if c.allowed && err != nil {
			t.Errorf("%s, verified=%v: expected allowed, got %v", c.env, c.live, err)
		}
		if !c.allowed && !errors.Is(err, domain.ErrMerchantInactive) {
			t.Errorf("%s, verified=%v: expected ErrMerchantInactive, got %v", c.env, c.live, err)
		}
	}
}
