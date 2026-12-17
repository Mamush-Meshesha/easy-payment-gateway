package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"payment-gateway/billing-service/internal/domain"
)

type BillingOrchestrator struct {
	repo          domain.BillingRepository
	paymentClient domain.PaymentClient
	mu            sync.Mutex
}

func NewBillingOrchestrator(repo domain.BillingRepository, pc domain.PaymentClient) *BillingOrchestrator {
	return &BillingOrchestrator{
		repo:          repo,
		paymentClient: pc,
	}
}

// ProcessDueSubscriptions scans for subscriptions requiring renewal or trial completion
func (s *BillingOrchestrator) ProcessDueSubscriptions() {
	s.mu.Lock()
	defer s.mu.Unlock()

	log.Println("Starting autonomous subscription billing cycle...")
	subs, err := s.repo.GetDueSubscriptions(time.Now().UTC())
	if err != nil {
		log.Printf("Failed to get due subscriptions: %v\n", err)
		return
	}

	for _, sub := range subs {
		log.Printf("Processing Subscription ID: %s for Customer: %s (Status: %s)\n", sub.ID, sub.CustomerID, sub.Status)

		// If TRIALING, trial period has ended -> graduate to ACTIVE
		if sub.Status == domain.SubscriptionStatusTrialing {
			log.Printf("Subscription %s trial period ended. Transitioning to ACTIVE.\n", sub.ID)
			_ = s.repo.UpdateSubscriptionStatus(sub.ID, domain.SubscriptionStatusActive)
			sub.Status = domain.SubscriptionStatusActive
		}

		// 1. Generate an itemized Invoice with VAT
		taxAmount := int64(math.Round(float64(sub.Plan.Amount) * 0.15)) // 15% VAT
		invoice := &domain.Invoice{
			ID:             uuid.Must(uuid.NewV7()),
			SubscriptionID: sub.ID,
			MerchantID:     sub.MerchantID,
			CustomerID:     sub.CustomerID,
			Amount:         sub.Plan.Amount,
			TaxAmount:      taxAmount,
			Currency:       sub.Plan.Currency,
			Status:         domain.InvoiceStatusOpen,
			AttemptCount:   1,
			DueDate:        time.Now().UTC().Add(24 * time.Hour), // 1 day grace
		}

		if err := s.repo.CreateInvoice(invoice); err != nil {
			log.Printf("Failed to create invoice for sub %s: %v\n", sub.ID, err)
			continue
		}

		// 2. Dispatch Payment (deterministic idempotency key per billing period)
		paymentID, err := s.paymentClient.ExecutePayment(
			sub.MerchantID,
			sub.DefaultPaymentMethodID,
			invoice.Amount,
			invoice.Currency,
			fmt.Sprintf("sub_charge_%s_%d", sub.ID, sub.CurrentPeriodEnd.Unix()),
		)

		if err != nil {
			log.Printf("Failed to execute payment for invoice %s (attempt 1): %v\n", invoice.ID, err)
			// Smart Dunning: Schedule Attempt 2 in 24 hours
			retryDelay := GetDunningRetryDelay(1)
			nextRetry := time.Now().UTC().Add(retryDelay)
			_ = s.repo.RecordInvoiceAttempt(invoice.ID, 1, &nextRetry, domain.InvoiceStatusOpen)
			_ = s.repo.UpdateSubscriptionStatus(sub.ID, domain.SubscriptionStatusPastDue)
			continue
		}

		// Payment successful or dispatched
		_ = s.repo.UpdateInvoiceStatus(invoice.ID, domain.InvoiceStatusOpen, paymentID)

		// 3. Advance billing period using interval and intervalCount
		nextStart, nextEnd := CalculateNextPeriod(sub.CurrentPeriodEnd, sub.Plan.Interval, sub.Plan.IntervalCount)
		_ = s.repo.UpdateSubscriptionPeriod(sub.ID, nextStart, nextEnd)
		log.Printf("Successfully processed subscription %s and generated invoice %s\n", sub.ID, invoice.ID)
	}
}

// RetryInvoice executes a smart dunning retry for a past-due subscription invoice
func (s *BillingOrchestrator) RetryInvoice(ctx context.Context, invoiceID uuid.UUID) (*domain.Invoice, error) {
	invoice, err := s.repo.GetInvoice(invoiceID)
	if err != nil {
		return nil, fmt.Errorf("invoice not found: %w", err)
	}
	if invoice.Status == domain.InvoiceStatusPaid {
		return invoice, nil
	}

	newAttempt := invoice.AttemptCount + 1

	// Attempt payment
	sub, err := s.repo.GetSubscription(invoice.SubscriptionID)
	if err != nil {
		return nil, fmt.Errorf("subscription not found: %w", err)
	}

	paymentID, err := s.paymentClient.ExecutePayment(
		invoice.MerchantID,
		sub.DefaultPaymentMethodID,
		invoice.Amount,
		invoice.Currency,
		fmt.Sprintf("sub_retry_%s_%d", invoice.ID, newAttempt),
	)

	if err != nil {
		log.Printf("[Dunning] Retry attempt %d failed for invoice %s: %v\n", newAttempt, invoice.ID, err)
		if newAttempt >= 4 {
			// Max retries exceeded -> Cancel subscription & mark UNCOLLECTIBLE
			_ = s.repo.RecordInvoiceAttempt(invoice.ID, newAttempt, nil, domain.InvoiceStatusUncollectible)
			_ = s.repo.UpdateSubscriptionStatus(invoice.SubscriptionID, domain.SubscriptionStatusCanceled)
			invoice.Status = domain.InvoiceStatusUncollectible
			invoice.AttemptCount = newAttempt
			return invoice, fmt.Errorf("maximum dunning attempts (3) exceeded: subscription canceled")
		}

		delay := GetDunningRetryDelay(newAttempt)
		nextRetry := time.Now().UTC().Add(delay)
		_ = s.repo.RecordInvoiceAttempt(invoice.ID, newAttempt, &nextRetry, domain.InvoiceStatusOpen)
		invoice.Status = domain.InvoiceStatusOpen
		invoice.AttemptCount = newAttempt
		invoice.NextRetryAt = &nextRetry
		return invoice, fmt.Errorf("payment retry attempt %d failed: next retry scheduled at %s", newAttempt, nextRetry.Format(time.RFC3339))
	}

	// Success -> Mark paid & reactivate subscription
	_ = s.repo.UpdateInvoiceStatus(invoice.ID, domain.InvoiceStatusPaid, paymentID)
	_ = s.repo.UpdateSubscriptionStatus(invoice.SubscriptionID, domain.SubscriptionStatusActive)
	invoice.Status = domain.InvoiceStatusPaid
	invoice.PaymentID = paymentID
	now := time.Now().UTC()
	invoice.PaidAt = &now

	return invoice, nil
}

// CalculateProration computes prorated billing amounts for mid-cycle plan changes
func CalculateProration(planAmount int64, daysUsed, totalDays int, currency string) *domain.ProrationQuote {
	if totalDays <= 0 {
		totalDays = 30
	}
	if daysUsed < 0 {
		daysUsed = 0
	}
	if daysUsed > totalDays {
		daysUsed = totalDays
	}
	daysRemaining := totalDays - daysUsed
	proratedAmount := int64(math.Round(float64(planAmount) * float64(daysRemaining) / float64(totalDays)))

	return &domain.ProrationQuote{
		PlanAmount:     planAmount,
		DaysUsed:       daysUsed,
		TotalDays:      totalDays,
		DaysRemaining:  daysRemaining,
		ProratedAmount: proratedAmount,
		Currency:       currency,
	}
}

// GetDunningRetryDelay computes backoff intervals: Attempt 1 = 24h, Attempt 2 = 48h, Attempt 3 = 72h
func GetDunningRetryDelay(attempt int) time.Duration {
	switch attempt {
	case 1:
		return 24 * time.Hour
	case 2:
		return 48 * time.Hour
	case 3:
		return 72 * time.Hour
	default:
		return 0
	}
}

// CalculateNextPeriod computes new subscription period start/end based on interval and count
func CalculateNextPeriod(currentEnd time.Time, interval string, count int) (time.Time, time.Time) {
	if count <= 0 {
		count = 1
	}
	nextStart := currentEnd
	var nextEnd time.Time

	switch strings.ToUpper(interval) {
	case "DAY", "DAILY":
		nextEnd = currentEnd.AddDate(0, 0, count)
	case "WEEK", "WEEKLY":
		nextEnd = currentEnd.AddDate(0, 0, count*7)
	case "YEAR", "YEARLY":
		nextEnd = currentEnd.AddDate(count, 0, 0)
	case "MONTH", "MONTHLY":
		fallthrough
	default:
		nextEnd = currentEnd.AddDate(0, count, 0)
	}

	return nextStart, nextEnd
}
