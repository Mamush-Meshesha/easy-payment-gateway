package workers

import (
	"context"
	"log"
	"payment-gateway/payment-service/internal/domain"
	"time"
)

// IdempotencyPruner deletes old idempotency keys, quotes nobody used and the
// phone numbers of old payments.
type IdempotencyPruner struct {
	repo          domain.PaymentRepository
	quotes        domain.QuoteRepository
	interval      time.Duration
	retentionDays int
	phoneDays     int
}

func NewIdempotencyPruner(repo domain.PaymentRepository, quotes domain.QuoteRepository, interval time.Duration, retentionDays, phoneDays int) *IdempotencyPruner {
	return &IdempotencyPruner{
		repo:          repo,
		quotes:        quotes,
		interval:      interval,
		retentionDays: retentionDays,
		phoneDays:     phoneDays,
	}
}

func (p *IdempotencyPruner) Start(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	log.Printf("Starting Idempotency Pruner (Interval: %v, Retention: %d days)", p.interval, p.retentionDays)

	for {
		select {
		case <-ctx.Done():
			log.Println("Stopping Idempotency Pruner...")
			return
		case <-ticker.C:
			p.prune(ctx)
		}
	}
}

func (p *IdempotencyPruner) prune(ctx context.Context) {
	olderThan := time.Now().AddDate(0, 0, -p.retentionDays)

	log.Printf("Pruning idempotency keys older than %v", olderThan)

	if n, err := p.quotes.PruneQuotes(ctx, olderThan); err != nil {
		log.Printf("Error pruning quotes: %v", err)
	} else {
		log.Printf("Pruned %d unused quotes", n)
	}

	if n, err := p.repo.ForgetMsisdns(ctx, time.Now().AddDate(0, 0, -p.phoneDays)); err != nil {
		log.Printf("Error deleting old phone numbers: %v", err)
	} else {
		log.Printf("Deleted the phone numbers of %d old payments", n)
	}

	deletedCount, err := p.repo.PruneIdempotencyKeys(ctx, olderThan)
	if err != nil {
		log.Printf("Error pruning idempotency keys: %v", err)
		return
	}

	log.Printf("Successfully pruned %d idempotency keys", deletedCount)
}
