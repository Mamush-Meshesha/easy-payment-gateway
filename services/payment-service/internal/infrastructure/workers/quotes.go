package workers

import (
	"context"
	"log"
	"time"

	"payment-gateway/payment-service/internal/domain"
)

// QuoteExpiryWorker tells merchants about quotes that expired unused. Quotes
// that expired longer than Since ago are old news and are skipped.
type QuoteExpiryWorker struct {
	quotes   domain.QuoteRepository
	Interval time.Duration
	Since    time.Duration
	Batch    int
}

func NewQuoteExpiryWorker(quotes domain.QuoteRepository) *QuoteExpiryWorker {
	return &QuoteExpiryWorker{quotes: quotes, Interval: time.Minute, Since: 24 * time.Hour, Batch: 100}
}

func (w *QuoteExpiryWorker) Start(ctx context.Context) {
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

// RunOnce announces one batch; the rest follows in the next runs.
func (w *QuoteExpiryWorker) RunOnce(ctx context.Context) {
	now := time.Now()
	if _, err := w.quotes.AnnounceExpired(ctx, now.Add(-w.Since), now, w.Batch); err != nil {
		log.Printf("[QUOTE] expired quotes not announced, will retry: %v", err)
	}
}
