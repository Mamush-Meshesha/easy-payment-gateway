package workers

import (
	"context"
	"log"
	"time"

	"payment-gateway/payment-service/internal/domain"
)

// ReturnWorker returns payments to their payers when the merchant could not be
// paid in the corridor's time.
type ReturnWorker struct {
	repo         domain.SettlementRepository
	orchestrator domain.PaymentOrchestrator
	Interval     time.Duration
	Batch        int
}

func NewReturnWorker(repo domain.SettlementRepository, orchestrator domain.PaymentOrchestrator) *ReturnWorker {
	return &ReturnWorker{repo: repo, orchestrator: orchestrator, Interval: time.Minute, Batch: 50}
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

// RunOnce takes the next step for one batch of returns.
func (w *ReturnWorker) RunOnce(ctx context.Context) {
	ids, err := w.repo.ListReturnsDue(ctx, w.Batch)
	if err != nil {
		log.Printf("[RETURN] fetch failed: %v", err)
		return
	}
	for _, id := range ids {
		if err := w.orchestrator.ReturnToPayer(ctx, id); err != nil {
			log.Printf("[RETURN] %v", err)
		}
	}
}
