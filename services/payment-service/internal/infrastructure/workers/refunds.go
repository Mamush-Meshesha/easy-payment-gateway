package workers

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/payment-service/internal/domain"
)

// RefundWorker goes on with refunds that did not end: no answer from the
// provider, or interrupted. Refunds older than GiveUpAfter need manual review.
type RefundWorker struct {
	db           *gorm.DB
	orchestrator domain.PaymentOrchestrator
	Interval     time.Duration
	QueryAfter   time.Duration
	GiveUpAfter  time.Duration
}

func NewRefundWorker(db *gorm.DB, orchestrator domain.PaymentOrchestrator) *RefundWorker {
	return &RefundWorker{db: db, orchestrator: orchestrator, Interval: time.Minute, QueryAfter: 2 * time.Minute, GiveUpAfter: 7 * 24 * time.Hour}
}

func (w *RefundWorker) Start(ctx context.Context) {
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

// RunOnce goes on with one batch of refunds.
func (w *RefundWorker) RunOnce(ctx context.Context) {
	now := time.Now()
	var ids []uuid.UUID
	err := w.db.WithContext(ctx).Model(&domain.Refund{}).
		Where("status IN ?", []domain.RefundState{domain.RefundStateRequested, domain.RefundStatePending, domain.RefundStateUnknown}).
		Where("created_at BETWEEN ? AND ?", now.Add(-w.GiveUpAfter), now.Add(-w.QueryAfter)).
		Order("created_at").Limit(50).Pluck("id", &ids).Error
	if err != nil {
		log.Printf("[REFUND] fetch failed: %v", err)
		return
	}
	for _, id := range ids {
		if err := w.orchestrator.ResolveRefund(ctx, id); err != nil {
			log.Printf("[REFUND] %v", err)
		}
	}
}
