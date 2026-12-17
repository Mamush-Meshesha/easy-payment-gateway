package kafka

import (
	"context"
	"encoding/json"
	"testing"

	"payment-gateway/ledger-service/internal/domain"

	"github.com/google/uuid"
)

type stubFreezeService struct {
	domain.LedgerService
	frozen   []uuid.UUID
	unfrozen []uuid.UUID
}

func (s *stubFreezeService) FreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	s.frozen = append(s.frozen, merchantID)
	return nil
}

func (s *stubFreezeService) UnfreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	s.unfrozen = append(s.unfrozen, merchantID)
	return nil
}

func TestMerchantEventsConsumer_FreezeAndUnfreeze(t *testing.T) {
	svc := &stubFreezeService{}
	c := &MerchantEventsConsumer{service: svc}
	ctx := context.Background()
	mid := uuid.New()

	marshal := func(eventType string, payload any) []byte {
		p, _ := json.Marshal(payload)
		env, _ := json.Marshal(MerchantEventEnvelope{EventID: uuid.NewString(), EventType: eventType, Payload: p})
		return env
	}

	// 1. Suspension freezes accounts
	c.handleMessage(ctx, marshal("merchant.status.changed", MerchantStatusChangedEvent{
		MerchantID: mid.String(), PreviousStatus: "ACTIVE", NewStatus: "SUSPENDED",
	}))
	if len(svc.frozen) != 1 || svc.frozen[0] != mid {
		t.Fatalf("expected FreezeAccounts for %s, got %v", mid, svc.frozen)
	}

	// 2. Reactivation from SUSPENDED unfreezes accounts
	c.handleMessage(ctx, marshal("merchant.status.changed", MerchantStatusChangedEvent{
		MerchantID: mid.String(), PreviousStatus: "SUSPENDED", NewStatus: "ACTIVE",
	}))
	if len(svc.unfrozen) != 1 || svc.unfrozen[0] != mid {
		t.Fatalf("expected UnfreezeAccounts for %s, got %v", mid, svc.unfrozen)
	}

	// 3. Initial activation from PENDING does not unfreeze; bad JSON/type/UUID are ignored cleanly
	c.handleMessage(ctx, marshal("merchant.status.changed", MerchantStatusChangedEvent{
		MerchantID: mid.String(), PreviousStatus: "PENDING", NewStatus: "ACTIVE",
	}))
	c.handleMessage(ctx, marshal("merchant.created", MerchantStatusChangedEvent{MerchantID: mid.String(), NewStatus: "SUSPENDED"}))
	c.handleMessage(ctx, marshal("merchant.status.changed", MerchantStatusChangedEvent{MerchantID: "not-a-uuid", NewStatus: "SUSPENDED"}))
	c.handleMessage(ctx, []byte("{invalid-json"))

	if len(svc.frozen) != 1 || len(svc.unfrozen) != 1 {
		t.Errorf("unexpected extra calls: frozen=%v unfrozen=%v", svc.frozen, svc.unfrozen)
	}
}

