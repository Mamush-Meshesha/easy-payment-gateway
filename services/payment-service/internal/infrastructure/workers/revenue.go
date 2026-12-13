package workers

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

// RevenueWorker gives the partners of a corridor their part of the fee of every
// payment that reached its merchant. A payment that goes back to its payer never
// gets that far, so a share is never taken back.
type RevenueWorker struct {
	repo     domain.RevenueRepository
	pricing  domain.PricingClient
	ledger   domain.LedgerClient
	Interval time.Duration
}

func NewRevenueWorker(repo domain.RevenueRepository, pricing domain.PricingClient, ledger domain.LedgerClient) *RevenueWorker {
	return &RevenueWorker{repo: repo, pricing: pricing, ledger: ledger, Interval: time.Minute}
}

func (w *RevenueWorker) Start(ctx context.Context) {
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

func (w *RevenueWorker) RunOnce(ctx context.Context) {
	payments := map[uuid.UUID]domain.Payment{}
	err := eachPage(func(after uuid.UUID, limit int) ([]uuid.UUID, error) {
		due, err := w.repo.ListRevenueDue(ctx, after, limit)
		ids := make([]uuid.UUID, 0, len(due))
		clear(payments)
		for _, p := range due {
			ids, payments[p.ID] = append(ids, p.ID), p
		}
		return ids, err
	}, func(id uuid.UUID) {
		p := payments[id]
		if err := w.share(ctx, &p); err != nil {
			log.Printf("[REVENUE] payment %s: %v", id, err)
		}
	})
	if err != nil {
		log.Printf("[REVENUE] fetch failed: %v", err)
	}
}

// share books the parts once: the ledger entry is idempotent by payment, so a
// repeat after a failed MarkRevenueShared posts nothing.
func (w *RevenueWorker) share(ctx context.Context, p *domain.Payment) error {
	parts, err := w.pricing.SplitRevenue(ctx, p.CorridorID, p.FeeAmount-p.TaxAmount)
	if err != nil {
		return err
	}
	if len(parts) > 0 {
		if err := w.ledger.ShareRevenue(ctx, p, parts); err != nil {
			return err
		}
	}
	return w.repo.MarkRevenueShared(ctx, p.ID, time.Now().UTC())
}
