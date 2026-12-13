package repository

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/payment-service/internal/domain"
)

type InvoiceRepositoryImpl struct{ db *gorm.DB }

func NewInvoiceRepository(db *gorm.DB) *InvoiceRepositoryImpl { return &InvoiceRepositoryImpl{db: db} }

type monthTotal struct {
	MerchantID  uuid.UUID
	Environment string
	domain.InvoiceLine
}

func (r *InvoiceRepositoryImpl) ListUnbilled(ctx context.Context, period string, from, to time.Time) ([]domain.MerchantMonth, error) {
	// Fees are charged when a payment succeeds and given back when its return starts.
	sum := func(happened *gorm.DB) ([]monthTotal, error) {
		var out []monthTotal
		err := r.db.WithContext(ctx).Table("payments").
			Select(`merchant_id, environment, currency, tax_country, COUNT(*) AS payments, SUM(amount) AS volume,
				SUM(fee_amount - tax_amount) AS fee, SUM(tax_amount) AS tax`).
			Where("id IN (?) AND fee_amount > 0", happened).
			Where("NOT EXISTS (SELECT 1 FROM fee_invoices i WHERE i.merchant_id = payments.merchant_id AND i.environment = payments.environment AND i.period = ?)", period).
			Group("merchant_id, environment, currency, tax_country").Scan(&out).Error
		return out, err
	}
	charged, err := sum(r.db.Model(&domain.PaymentStateHistory{}).Select("payment_id").
		Where("to_status = ? AND created_at >= ? AND created_at < ?", domain.StateSucceeded, from, to))
	if err != nil {
		return nil, err
	}
	returned, err := sum(r.db.Model(&domain.PaymentLeg{}).Select("payment_id").
		Where("leg = ? AND started_at >= ? AND started_at < ?", domain.LegReturn, from, to))
	if err != nil {
		return nil, err
	}

	type who struct {
		merchant    uuid.UUID
		environment string
	}
	type what struct {
		who
		currency, taxCountry string
	}
	lines := map[what]*domain.InvoiceLine{}
	line := func(t monthTotal) *domain.InvoiceLine {
		k := what{who{t.MerchantID, t.Environment}, t.Currency, t.TaxCountry}
		if lines[k] == nil {
			lines[k] = &domain.InvoiceLine{Currency: t.Currency, TaxCountry: t.TaxCountry}
		}
		return lines[k]
	}
	for _, t := range charged {
		l := line(t)
		l.Payments, l.Volume, l.Fee, l.Tax = t.Payments, t.Volume, t.Fee, t.Tax
	}
	for _, t := range returned {
		l := line(t)
		l.Returned, l.Volume, l.Fee, l.Tax = t.Payments, l.Volume-t.Volume, l.Fee-t.Fee, l.Tax-t.Tax
	}
	months := map[who]*domain.MerchantMonth{}
	for k, l := range lines {
		if months[k.who] == nil {
			months[k.who] = &domain.MerchantMonth{MerchantID: k.merchant, Environment: k.environment}
		}
		months[k.who].Lines = append(months[k.who].Lines, *l)
	}
	out := make([]domain.MerchantMonth, 0, len(months))
	for _, m := range months {
		sort.Slice(m.Lines, func(i, j int) bool {
			a, b := m.Lines[i], m.Lines[j]
			return a.Currency+a.TaxCountry < b.Currency+b.TaxCountry
		})
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MerchantID.String() < out[j].MerchantID.String() })
	return out, nil
}

// IssueInvoice: the unique number makes one of two concurrent issues fail; the
// next run issues it, so no number is skipped.
func (r *InvoiceRepositoryImpl) IssueInvoice(ctx context.Context, i *domain.Invoice) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		i.Year = i.IssuedAt.Year()
		if err := tx.Model(&domain.Invoice{}).Where("environment = ? AND year = ?", i.Environment, i.Year).
			Select("COALESCE(MAX(sequence), 0) + 1").Scan(&i.Sequence).Error; err != nil {
			return err
		}
		return tx.Create(i).Error
	})
}

func (r *InvoiceRepositoryImpl) ListInvoices(ctx context.Context, merchantID uuid.UUID, environment string, limit int) ([]domain.Invoice, error) {
	var out []domain.Invoice
	err := r.db.WithContext(ctx).Where("merchant_id = ? AND environment = ?", merchantID, environment).
		Order("period DESC").Limit(limit).Find(&out).Error
	return out, err
}
