package service

import (
	"context"
	"log"
	"time"

	"payment-gateway/settlement-service/internal/domain"
)

// PayoutStatusWorker resolves payouts whose outcome is not known yet: a
// ledger reservation without a definite answer (retried, idempotent), a
// reserved payout not sent yet, and
// provider payouts accepted but unconfirmed, timed out, or interrupted, and
// refused ones whose money is not back in the balance yet.
// Payouts waiting longer than their corridor allows (withdrawals: GiveUpAfter)
// need manual review; their funds stay reserved.
type PayoutStatusWorker struct {
	repo        domain.PayoutRepository
	svc         SettlementService
	Interval    time.Duration
	QueryAfter  time.Duration
	GiveUpAfter time.Duration
	now         func() time.Time
}

func NewPayoutStatusWorker(repo domain.PayoutRepository, svc SettlementService) *PayoutStatusWorker {
	return &PayoutStatusWorker{
		repo: repo, svc: svc,
		Interval: time.Minute, QueryAfter: 2 * time.Minute, GiveUpAfter: 24 * time.Hour,
		now: time.Now,
	}
}

func (w *PayoutStatusWorker) Start(ctx context.Context) {
	log.Printf("Starting payout status worker (every %s, payouts waiting %s-%s)", w.Interval, w.QueryAfter, w.GiveUpAfter)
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

// RunOnce resolves one batch of waiting payouts.
func (w *PayoutStatusWorker) RunOnce(ctx context.Context) {
	now := w.now()
	payouts, err := w.repo.ListPayoutsToResolve(ctx,
		[]domain.PayoutState{domain.StateReserving, domain.StateReserveUnknown, domain.StateFundsReserved, domain.StateProcessing, domain.StateUnknown, domain.StateSubmitting, domain.StateReleasing},
		now.Add(-w.GiveUpAfter), now.Add(-w.QueryAfter), 50)
	if err != nil {
		log.Printf("[PAYOUT STATUS] fetch failed: %v", err)
		return
	}
	for _, p := range payouts {
		if err := w.svc.ResolvePayout(ctx, p.ID); err != nil {
			log.Printf("[PAYOUT STATUS] %v", err)
		}
	}
}
