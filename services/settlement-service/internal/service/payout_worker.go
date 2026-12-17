package service

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	gomigrate "payment-gateway/go-migrate"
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
	AtOnce      int // see eachPayout
	LockDB      *sql.DB
	now         func() time.Time
}

func NewPayoutStatusWorker(repo domain.PayoutRepository, svc SettlementService) *PayoutStatusWorker {
	return &PayoutStatusWorker{
		repo: repo, svc: svc,
		Interval: time.Minute, QueryAfter: 2 * time.Minute, GiveUpAfter: 24 * time.Hour,
		AtOnce: 1, now: time.Now,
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
			if w.LockDB != nil {
				if _, err := gomigrate.TryWithAdvisoryLock(ctx, w.LockDB, "job:settlement:payout_status", func(ctx context.Context) error {
					w.RunOnce(ctx)
					return nil
				}); err != nil {
					log.Printf("Payout status worker advisory lock error: %v", err)
				}
				continue
			}
			w.RunOnce(ctx)
		}
	}
}

// RunOnce asks about every waiting payout once. It goes through all of them: the
// oldest can be ones that do not end yet, and must not hold up the others.
func (w *PayoutStatusWorker) RunOnce(ctx context.Context) {
	now, after := w.now(), uuid.Nil
	for {
		payouts, err := w.repo.ListPayoutsToResolve(ctx,
			[]domain.PayoutState{domain.StateReserving, domain.StateReserveUnknown, domain.StateFundsReserved, domain.StateProcessing, domain.StateUnknown, domain.StateSubmitting, domain.StateReleasing},
			now.Add(-w.GiveUpAfter), now.Add(-w.QueryAfter), after, payoutsPerPage)
		if err != nil {
			log.Printf("[PAYOUT STATUS] fetch failed: %v", err)
			return
		}
		eachPayout(w.AtOnce, payouts, func(p *domain.Payout) {
			if err := w.svc.ResolvePayout(ctx, p.ID); err != nil {
				log.Printf("[PAYOUT STATUS] %v", err)
			}
		})
		if len(payouts) < payoutsPerPage || payouts[len(payouts)-1].ID == after {
			return // the last page, or the same page again
		}
		after = payouts[len(payouts)-1].ID
	}
}

const payoutsPerPage = 50

// eachPayout does up to atOnce payouts at the same time, so that a partner that
// does not answer does not hold up the payouts of every other country.
func eachPayout(atOnce int, payouts []*domain.Payout, do func(*domain.Payout)) {
	var page errgroup.Group
	page.SetLimit(atOnce)
	for _, p := range payouts {
		page.Go(func() error { do(p); return nil })
	}
	_ = page.Wait() // do never returns an error
}
