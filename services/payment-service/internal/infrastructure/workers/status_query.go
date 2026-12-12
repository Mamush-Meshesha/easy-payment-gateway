package workers

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"

	"payment-gateway/payment-service/internal/domain"
)

// StatusQueryWorker asks providers about payments still waiting for a callback
// (lost or delayed notifications). It only looks at payments that have waited
// at least QueryAfter and at most the corridor's collect timeout (domestic:
// GiveUpAfter); older ones need manual review.
type StatusQueryWorker struct {
	db           *gorm.DB
	orchestrator domain.PaymentOrchestrator
	Interval     time.Duration
	QueryAfter   time.Duration
	GiveUpAfter  time.Duration
}

func NewStatusQueryWorker(db *gorm.DB, orchestrator domain.PaymentOrchestrator) *StatusQueryWorker {
	return &StatusQueryWorker{
		db: db, orchestrator: orchestrator,
		Interval: time.Minute, QueryAfter: 2 * time.Minute, GiveUpAfter: 24 * time.Hour,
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

// RunOnce queries one batch of waiting payments.
func (w *StatusQueryWorker) RunOnce(ctx context.Context) {
	now := time.Now()
	var payments []domain.Payment
	err := w.db.WithContext(ctx).
		Where("status IN ?", []domain.PaymentState{domain.StatePending, domain.StateRequiresAction, domain.StateUnknown}).
		Where("provider_ref <> ''").
		Where("updated_at <= ?", now.Add(-w.QueryAfter)).
		// The corridor says how long to ask; a domestic payment has no corridor.
		Where("collect_until >= ? OR (collect_until IS NULL AND updated_at >= ?)", now, now.Add(-w.GiveUpAfter)).
		Order("updated_at").Limit(50).Find(&payments).Error
	if err != nil {
		log.Printf("[STATUS QUERY] fetch failed: %v", err)
		return
	}
	for _, p := range payments {
		if err := w.orchestrator.QueryPendingPayment(ctx, p.ID); err != nil {
			log.Printf("[STATUS QUERY] %v", err)
		}
	}
}
