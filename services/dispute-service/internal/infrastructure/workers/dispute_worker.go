package workers

import (
	"context"
	"database/sql"
	"log"
	"time"

	"payment-gateway/dispute-service/internal/service"
	gomigrate "payment-gateway/go-migrate"
)

// DisputeWorker forfeits disputes that were not answered in time and finishes
// moving disputed money. Decisions come from the schemes, through the system
// API; the worker never makes one for a dispute that was answered.
type DisputeWorker struct {
	orchestrator *service.DisputeOrchestrator
	LockDB       *sql.DB
	Interval     time.Duration
	Batch        int
}

func NewDisputeWorker(orchestrator *service.DisputeOrchestrator) *DisputeWorker {
	return &DisputeWorker{orchestrator: orchestrator, Interval: 30 * time.Second, Batch: 50}
}

func (w *DisputeWorker) Start(ctx context.Context) {
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if w.LockDB != nil {
				if _, err := gomigrate.TryWithAdvisoryLock(ctx, w.LockDB, "job:dispute:worker", func(ctx context.Context) error {
					w.RunOnce(ctx)
					return nil
				}); err != nil {
					log.Printf("[DISPUTE] advisory lock error: %v", err)
				}
				continue
			}
			w.RunOnce(ctx)
		}
	}
}

func (w *DisputeWorker) RunOnce(ctx context.Context) {
	if n, err := w.orchestrator.ExpireOverdueDisputes(ctx); err != nil {
		log.Printf("[DISPUTE] overdue disputes: %v", err)
	} else if n > 0 {
		log.Printf("[DISPUTE] forfeited %d overdue disputes", n)
	}
	if err := w.orchestrator.SettleMoney(w.Batch); err != nil {
		log.Printf("[DISPUTE] unsettled disputes: %v", err)
	}
}
