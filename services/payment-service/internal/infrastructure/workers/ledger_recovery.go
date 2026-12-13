package workers

import (
	"context"
	"log"
	"payment-gateway/payment-service/internal/domain"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type LedgerRecoveryWorker struct {
	db           *gorm.DB
	ledger       domain.LedgerClient
	pricing      domain.PricingClient
	orchestrator domain.PaymentOrchestrator
}

func NewLedgerRecoveryWorker(db *gorm.DB, ledger domain.LedgerClient, pricing domain.PricingClient, orchestrator domain.PaymentOrchestrator) *LedgerRecoveryWorker {
	return &LedgerRecoveryWorker{
		db:           db,
		ledger:       ledger,
		pricing:      pricing,
		orchestrator: orchestrator,
	}
}

func (w *LedgerRecoveryWorker) Start(ctx context.Context) {
	log.Println("Starting Ledger Recovery Worker")
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.processRecovery(ctx)
		}
	}
}

// processRecovery retries completion of payments the provider confirmed but whose
// ledger entry is not posted yet. It goes through the orchestrator, so it uses the
// same fee, provider reference, state history and outbox as the live path.
func (w *LedgerRecoveryWorker) processRecovery(ctx context.Context) {
	err := eachPage(func(after uuid.UUID, limit int) ([]uuid.UUID, error) {
		return idsAfter(w.db.WithContext(ctx).Model(&domain.Payment{}).Where("status = ?", domain.StateCompletionPending), after, limit)
	}, func(id uuid.UUID) {
		if err := w.orchestrator.RetryCompletion(ctx, id); err != nil {
			log.Printf("Ledger recovery: %v", err)
			return
		}
		log.Printf("Ledger recovery: payment %s completed", id)
	})
	if err != nil {
		log.Printf("Failed to fetch COMPLETION_PENDING payments: %v", err)
	}
}
