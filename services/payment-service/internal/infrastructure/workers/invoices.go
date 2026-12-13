package workers

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

// catchUpMonths is how many past months are looked at, so a month that could not
// be billed, for example while the service was down, still is.
const catchUpMonths = 3

// InvoiceWorker bills every merchant for the fees of each month that ended.
type InvoiceWorker struct {
	repo      domain.InvoiceRepository
	merchants domain.MerchantClient
	seller    domain.InvoiceParty
	Interval  time.Duration
}

func NewInvoiceWorker(repo domain.InvoiceRepository, merchants domain.MerchantClient, seller domain.InvoiceParty) *InvoiceWorker {
	return &InvoiceWorker{repo: repo, merchants: merchants, seller: seller, Interval: time.Hour}
}

func (w *InvoiceWorker) Start(ctx context.Context) {
	if w.seller.Name == "" || w.seller.TaxID == "" {
		log.Printf("[INVOICE] INVOICE_SELLER_NAME and INVOICE_SELLER_TAX_ID are not set: no LIVE invoice is issued")
	}
	w.RunOnce(ctx, time.Now())
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.RunOnce(ctx, time.Now())
		}
	}
}

func (w *InvoiceWorker) RunOnce(ctx context.Context, now time.Time) {
	now = now.UTC()
	this := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for back := catchUpMonths; back > 0; back-- { // oldest first, so the numbers follow the months
		from := this.AddDate(0, -back, 0)
		period := from.Format("2006-01")
		months, err := w.repo.ListUnbilled(ctx, period, from, from.AddDate(0, 1, 0))
		if err != nil {
			log.Printf("[INVOICE] %s: %v", period, err)
			return
		}
		for _, m := range months {
			if err := w.issue(ctx, m, period, now); err != nil {
				log.Printf("[INVOICE] merchant %s, %s: %v", m.MerchantID, period, err)
			}
		}
	}
}

func (w *InvoiceWorker) issue(ctx context.Context, m domain.MerchantMonth, period string, now time.Time) error {
	if strings.EqualFold(m.Environment, "LIVE") && (w.seller.Name == "" || w.seller.TaxID == "") {
		return nil // said once at the start
	}
	buyer, err := w.merchants.GetMerchantProfile(ctx, m.MerchantID)
	if err != nil {
		return err
	}
	return w.repo.IssueInvoice(ctx, &domain.Invoice{
		ID: uuid.Must(uuid.NewV7()), MerchantID: m.MerchantID, Environment: m.Environment, Period: period, IssuedAt: now,
		Seller: w.seller, Buyer: domain.InvoiceParty{Name: buyer.LegalName, Country: buyer.Country, TaxID: buyer.TaxID}, Lines: m.Lines,
	})
}
