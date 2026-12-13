package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"
)

// neverEnds has 120 payouts that stay where they are, and counts who was asked about.
type neverEnds struct {
	domain.PayoutRepository
	service.SettlementService
	ids   []uuid.UUID // in order
	asked map[uuid.UUID]int
}

func (s *neverEnds) ListPayoutsToResolve(_ context.Context, _ []domain.PayoutState, _, _ time.Time, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var out []*domain.Payout
	for _, id := range s.ids {
		if id.String() > after.String() && len(out) < limit {
			out = append(out, &domain.Payout{ID: id})
		}
	}
	return out, nil
}

func (s *neverEnds) ResolvePayout(_ context.Context, id uuid.UUID) error {
	s.asked[id]++
	return nil
}

// Payouts that do not end must not keep the others from being asked about.
func TestPayoutStatus_ManyWaitingDoNotHoldUpTheRest(t *testing.T) {
	s := &neverEnds{asked: map[uuid.UUID]int{}}
	for range 120 {
		s.ids = append(s.ids, uuid.Must(uuid.NewV7()))
	}
	service.NewPayoutStatusWorker(s, s).RunOnce(context.Background())
	if len(s.asked) != 120 {
		t.Fatalf("asked about %d of 120 payouts", len(s.asked))
	}
}
