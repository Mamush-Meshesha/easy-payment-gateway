package service

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/payment-service/internal/domain"

	"github.com/google/uuid"
)

// keyMerchant accepts one API key, belonging to one merchant and environment.
type keyMerchant struct {
	MockMerchantClient
	key        string
	merchantID uuid.UUID
	env        string
}

func (m *keyMerchant) ValidateApiKey(ctx context.Context, apiKey string) (bool, uuid.UUID, string, error) {
	if apiKey != m.key {
		return false, uuid.Nil, "", nil
	}
	return true, m.merchantID, m.env, nil
}

// envRepo stores one payment and honours the environment filter like the real repository.
type envRepo struct {
	MockPaymentRepo
	stored *domain.Payment
}

func (r *envRepo) GetPaymentByID(ctx context.Context, id uuid.UUID, env string) (*domain.Payment, error) {
	if r.stored == nil || r.stored.ID != id || (env != "" && r.stored.Environment != env) {
		return nil, domain.ErrPaymentNotFound
	}
	return r.stored, nil
}

func TestGetPaymentForAPIKey(t *testing.T) {
	owner := uuid.New()
	payment := &domain.Payment{ID: uuid.New(), MerchantID: owner, Environment: "TEST"}

	cases := map[string]struct {
		key, keyEnv string
		keyOwner    uuid.UUID
		paymentID   uuid.UUID
		want        error
	}{
		"owner, same environment":  {key: "sk_test_owner", keyEnv: "TEST", keyOwner: owner, paymentID: payment.ID},
		"another merchant's key":   {key: "sk_test_other", keyEnv: "TEST", keyOwner: uuid.New(), paymentID: payment.ID, want: domain.ErrPaymentNotFound},
		"owner, other environment": {key: "sk_live_owner", keyEnv: "LIVE", keyOwner: owner, paymentID: payment.ID, want: domain.ErrPaymentNotFound},
		"unknown payment":          {key: "sk_test_owner", keyEnv: "TEST", keyOwner: owner, paymentID: uuid.New(), want: domain.ErrPaymentNotFound},
		"invalid key":              {key: "", keyEnv: "TEST", keyOwner: owner, paymentID: payment.ID, want: domain.ErrInvalidAPIKey},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			merchant := &keyMerchant{key: "configured", merchantID: c.keyOwner, env: c.keyEnv}
			if c.key != "" {
				merchant.key = c.key
			}
			orch := NewPaymentOrchestrator(&envRepo{stored: payment}, merchant, &MockCache{}, &MockRiskClient{action: "ALLOW"}, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

			got, err := orch.GetPaymentForAPIKey(context.Background(), c.key, c.paymentID)
			if c.want != nil {
				if !errors.Is(err, c.want) || got != nil {
					t.Fatalf("want %v and no payment, got %v, %v", c.want, got, err)
				}
				return
			}
			if err != nil || got == nil || got.ID != payment.ID {
				t.Fatalf("want the payment, got %v, %v", got, err)
			}
		})
	}
}
