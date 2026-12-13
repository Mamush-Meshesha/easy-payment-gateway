package domain

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Invoice is a merchant's bill for the fees of one month. They were taken out
// of its payments already, so there is nothing left to pay. An invoice never
// changes once it is issued.
type Invoice struct {
	ID          uuid.UUID     `gorm:"type:uuid;primaryKey"`
	MerchantID  uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_fee_invoice_period"`
	Environment string        `gorm:"type:varchar(10);not null;uniqueIndex:idx_fee_invoice_period;uniqueIndex:idx_fee_invoice_number"`
	Period      string        `gorm:"type:varchar(7);not null;uniqueIndex:idx_fee_invoice_period"` // YYYY-MM, UTC
	Year        int           `gorm:"not null;uniqueIndex:idx_fee_invoice_number"`                 // of issue
	Sequence    int64         `gorm:"not null;uniqueIndex:idx_fee_invoice_number"`                 // without gaps in a year
	Seller      InvoiceParty  `gorm:"type:text;not null;serializer:json"`
	Buyer       InvoiceParty  `gorm:"type:text;not null;serializer:json"`
	Lines       []InvoiceLine `gorm:"type:text;not null;serializer:json"`
	IssuedAt    time.Time     `gorm:"not null"`
}

// TableName: billing-service has the table invoices, for subscriptions.
func (Invoice) TableName() string { return "fee_invoices" }

// Number is what the invoice is called, e.g. INV-2026-000042.
func (i *Invoice) Number() string {
	prefix := "INV"
	if i.Environment != "LIVE" {
		prefix = "TEST"
	}
	return fmt.Sprintf("%s-%d-%06d", prefix, i.Year, i.Sequence)
}

type InvoiceParty struct {
	Name    string `json:"name"`
	Country string `json:"country,omitempty"`
	TaxID   string `json:"taxId,omitempty"`
	Address string `json:"address,omitempty"`
}

// InvoiceLine sums the fees of a month in one currency. Payments that went back
// to their payers are taken off, as their fees were given back.
type InvoiceLine struct {
	Currency   string `json:"currency"`
	TaxCountry string `json:"taxCountry,omitempty"` // whose tax Tax is
	Payments   int64  `json:"payments"`
	Returned   int64  `json:"returned"`
	Volume     int64  `json:"volume"`
	Fee        int64  `json:"fee"` // without tax
	Tax        int64  `json:"tax"`
}

// MerchantMonth is what a merchant is to be billed for a month.
type MerchantMonth struct {
	MerchantID  uuid.UUID
	Environment string
	Lines       []InvoiceLine
}

type InvoiceRepository interface {
	// ListUnbilled returns the merchants that paid fees in [from, to) and have no
	// invoice for the period.
	ListUnbilled(ctx context.Context, period string, from, to time.Time) ([]MerchantMonth, error)
	// IssueInvoice gives the invoice the next number of its year and stores it.
	IssueInvoice(ctx context.Context, i *Invoice) error
	// ListInvoices returns a merchant's invoices, newest first.
	ListInvoices(ctx context.Context, merchantID uuid.UUID, environment string, limit int) ([]Invoice, error)
}
