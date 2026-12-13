package workers

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/payment-service/internal/domain"
)

// StatusQueryWorker asks providers about payments still waiting for a callback
// (lost or delayed notifications), whose provider answer was lost, or which an
// interrupted request left in PROCESSING. It only looks at payments that have waited
// at least QueryAfter and at most the corridor's collect timeout (domestic:
// GiveUpAfter); older ones need manual review.
type StatusQueryWorker struct {
	db           *gorm.DB
	orchestrator domain.PaymentOrchestrator
	Interval     time.Duration
	QueryAfter   time.Duration
	GiveUpAfter  time.Duration
	// AtOnce is how many providers are asked at the same time, so that one that
	// does not answer does not hold up the payments of the others.
	AtOnce int
}

func NewStatusQueryWorker(db *gorm.DB, orchestrator domain.PaymentOrchestrator) *StatusQueryWorker {
	return &StatusQueryWorker{
		db: db, orchestrator: orchestrator,
		Interval: time.Minute, QueryAfter: 2 * time.Minute, GiveUpAfter: 24 * time.Hour, AtOnce: 1,
	}
}

func (w *StatusQueryWorker) Start(ctx context.Context) {
	log.Printf("Starting status query worker (every %s, payments waiting %s-%s)", w.Interval, w.QueryAfter, w.GiveUpAfter)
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

// RunOnce queries every waiting payment once.
func (w *StatusQueryWorker) RunOnce(ctx context.Context) {
	now := time.Now()
	// Interrupted before it reached a provider: nobody paid, and nobody will.
	err := eachPage(func(after uuid.UUID, limit int) ([]uuid.UUID, error) {
		return idsAfter(w.db.WithContext(ctx).Model(&domain.Payment{}).
			Where("status = ? AND created_at <= ?", domain.StateCreated, now.Add(-domain.StartWithin)), after, limit)
	}, func(id uuid.UUID) {
		if err := w.orchestrator.FailUnstarted(ctx, id); err != nil {
			log.Printf("[STATUS QUERY] payment %s that did not start: %v", id, err)
		}
	})
	if err != nil {
		log.Printf("[STATUS QUERY] fetch of payments that did not start failed: %v", err)
	}
	err = eachPageAtOnce(w.AtOnce, func(after uuid.UUID, limit int) ([]uuid.UUID, error) {
		return idsAfter(w.db.WithContext(ctx).Model(&domain.Payment{}).
			Where("status IN ?", []domain.PaymentState{domain.StatePending, domain.StateRequiresAction, domain.StateUnknown, domain.StateProcessing}).
			Where("updated_at <= ?", now.Add(-w.QueryAfter)).
			// The corridor says how long to ask; a domestic payment has no corridor.
			Where("collect_until >= ? OR (collect_until IS NULL AND updated_at >= ?)", now, now.Add(-w.GiveUpAfter)), after, limit)
	}, func(id uuid.UUID) {
		if err := w.orchestrator.QueryPendingPayment(ctx, id); err != nil {
			log.Printf("[STATUS QUERY] %v", err)
		}
	})
	if err != nil {
		log.Printf("[STATUS QUERY] fetch failed: %v", err)
	}
}
