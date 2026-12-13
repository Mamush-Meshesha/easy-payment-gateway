package workers

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

// ReturnWorker returns payments to their payers when the merchant could not be
// paid in the corridor's time.
type ReturnWorker struct {
	repo         domain.SettlementRepository
	orchestrator domain.PaymentOrchestrator
	Interval     time.Duration
}

func NewReturnWorker(repo domain.SettlementRepository, orchestrator domain.PaymentOrchestrator) *ReturnWorker {
	return &ReturnWorker{repo: repo, orchestrator: orchestrator, Interval: time.Minute}
}

func (w *ReturnWorker) Start(ctx context.Context) {
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.RunOnce(ctx)
		}
	}
}

// RunOnce takes the next step for every return that is due.
func (w *ReturnWorker) RunOnce(ctx context.Context) {
	err := eachPage(func(after uuid.UUID, limit int) ([]uuid.UUID, error) {
		return w.repo.ListReturnsDue(ctx, after, limit)
	}, func(id uuid.UUID) {
		if err := w.orchestrator.ReturnToPayer(ctx, id); err != nil {
			log.Printf("[RETURN] %v", err)
		}
	})
	if err != nil {
		log.Printf("[RETURN] fetch failed: %v", err)
	}
}
