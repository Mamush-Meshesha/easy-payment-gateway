package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/settlement-service/internal/domain"

	"github.com/google/uuid"
)

// WithPayments connects payment-service, whose settled cross-border payments
// become payouts.
func WithPayments(c domain.PaymentClient) Option {
	return func(s *SettlementServiceImpl) { s.payments = c }
}

// CreatePaymentPayout stores the payout a settled cross-border payment needs:
// one per attempt, however often it is called. After a failed payout it waits
// for the retry time, or for the merchant to change the payout destination.
// StartPaymentPayout sends it.
func (s *SettlementServiceImpl) CreatePaymentPayout(ctx context.Context, due domain.PayoutDue) error {
	dest, err := s.destination(ctx, due.MerchantID, due.Currency)
	if err != nil {
		return fmt.Errorf("payment %s: %w", due.PaymentID, err)
	}
	if due.Attempt > 1 && (due.RetryAt == nil || time.Now().Before(*due.RetryAt)) {
		failed, err := s.repo.GetPaymentPayout(ctx, due.PaymentID, due.Attempt-1)
		if err != nil {
			return fmt.Errorf("payment %s: previous payout: %w", due.PaymentID, err)
		}
		if failed == nil || failed.GoesTo(dest) {
			return nil
		}
	}
	p := s.newPayout(due.MerchantID, due.Currency, due.Amount, fmt.Sprintf("payment:%s:%d", due.PaymentID, due.Attempt), dest)
	p.PaymentID, p.PaymentAttempt = &due.PaymentID, due.Attempt
	if due.Timeout > 0 {
		until := time.Now().Add(due.Timeout)
		p.ResolveUntil = &until
	}
	if _, err := s.store(ctx, p); err != nil {
		return fmt.Errorf("payment %s: %w", due.PaymentID, err)
	}
	return nil
}

// StartPaymentPayout announces a new payout to payment-service and sends it only
// once that is accepted, so a payment being returned to its payer is never paid
// out as well.
func (s *SettlementServiceImpl) StartPaymentPayout(ctx context.Context, p *domain.Payout) error {
	announced := *p
	announced.Status = domain.StateReserving // the leg is PENDING from here on
	err := s.payments.RecordPayout(ctx, &announced)
	if errors.Is(err, domain.ErrPayoutNotWanted) {
		log.Printf("[PAYMENT PAYOUT] payout %s dropped: %v", p.ID, err)
		if err := s.repo.UpdatePayoutState(ctx, p.ID, domain.StateCreated, domain.StateFailed, nil); err != nil {
			return err
		}
		return s.repo.SetReportedState(ctx, p.ID, domain.StateFailed) // nothing to tell
	}
	if err != nil {
		return fmt.Errorf("payout %s waits: %w", p.ID, err)
	}
	return s.ProcessSettlement(ctx, p.ID)
}

// checkFreeBalance refuses a manual withdrawal that would take money
// cross-border payouts still have to pay. Payouts that already hold their
// money in the ledger are no longer in the balance.
func (s *SettlementServiceImpl) checkFreeBalance(ctx context.Context, merchantID uuid.UUID, currency string, amount int64) error {
	if s.payments == nil {
		return nil
	}
	held, err := s.repo.HeldForPayments(ctx, merchantID, s.environment, currency)
	if err != nil {
		return fmt.Errorf("payouts under way: %w", err)
	}
	now := time.Now()
	st, err := s.ledgerClient.GetMerchantStatement(ctx, merchantID, s.environment, currency, now, now.Add(time.Hour))
	if err != nil {
		return fmt.Errorf("merchant balance: %w", err)
	}
	unpaid, err := s.payments.UnpaidAmount(ctx, merchantID, s.environment, currency)
	if err != nil {
		return err
	}
	if free := st.Closing - max(unpaid-held, 0); amount > free {
		return fmt.Errorf("%w: %d %s free", domain.ErrOwedToPayments, max(free, 0), currency)
	}
	return nil
}

// PaymentPayoutWorker pays out settled cross-border payments, and tells
// payment-service how each of those payouts is going. Both are repeated until
// they succeed, so nothing is lost when a service is down. A payment whose
// merchant has no payout destination waits until there is one.
type PaymentPayoutWorker struct {
	repo        domain.PayoutRepository
	payments    domain.PaymentClient
	svc         SettlementService
	environment string
	Interval    time.Duration
	Batch       int
	AtOnce      int // see eachPayout
	LockDB      *sql.DB
}

func NewPaymentPayoutWorker(repo domain.PayoutRepository, payments domain.PaymentClient, svc SettlementService, environment string) *PaymentPayoutWorker {
	return &PaymentPayoutWorker{repo: repo, payments: payments, svc: svc, environment: environment, Interval: time.Minute, Batch: 50, AtOnce: 1}
}

func (w *PaymentPayoutWorker) Start(ctx context.Context) {
	log.Printf("Starting cross-border payout worker (every %s, %s)", w.Interval, w.environment)
	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if w.LockDB != nil {
				if _, err := gomigrate.TryWithAdvisoryLock(ctx, w.LockDB, "job:settlement:payment_payouts", func(ctx context.Context) error {
					w.RunOnce(ctx)
					return nil
				}); err != nil {
					log.Printf("Cross-border payout worker advisory lock error: %v", err)
				}
				continue
			}
			w.RunOnce(ctx)
		}
	}
}

// RunOnce creates and sends what is due, then reports every payout that changed.
func (w *PaymentPayoutWorker) RunOnce(ctx context.Context) {
	w.createDue(ctx)
	w.start(ctx)
	w.report(ctx)
}

func (w *PaymentPayoutWorker) createDue(ctx context.Context) {
	after := uuid.Nil
	for {
		due, err := w.payments.ListPayoutsDue(ctx, w.environment, after, w.Batch)
		if err != nil {
			log.Printf("[PAYMENT PAYOUT] fetch failed: %v", err)
			return
		}
		for _, d := range due {
			if err := w.svc.CreatePaymentPayout(ctx, d); err != nil {
				log.Printf("[PAYMENT PAYOUT] %v", err)
			}
		}
		if len(due) < w.Batch || due[len(due)-1].PaymentID == after {
			return // the last page, or the same page again
		}
		after = due[len(due)-1].PaymentID // past the ones that have to wait
	}
}

// start sends the new payouts, and those an earlier run could not announce.
func (w *PaymentPayoutWorker) start(ctx context.Context) {
	after := uuid.Nil
	for {
		payouts, err := w.repo.ListNewPaymentPayouts(ctx, after, w.Batch)
		if err != nil {
			log.Printf("[PAYMENT PAYOUT] fetch of new payouts failed: %v", err)
			return
		}
		eachPayout(w.AtOnce, payouts, func(p *domain.Payout) {
			if err := w.svc.StartPaymentPayout(ctx, p); err != nil {
				log.Printf("[PAYMENT PAYOUT] %v", err)
			}
		})
		if len(payouts) < w.Batch || payouts[len(payouts)-1].ID == after {
			return
		}
		after = payouts[len(payouts)-1].ID
	}
}

func (w *PaymentPayoutWorker) report(ctx context.Context) {
	after := uuid.Nil
	for {
		payouts, err := w.repo.ListUnreportedPayouts(ctx, after, w.Batch)
		if err != nil {
			log.Printf("[PAYMENT PAYOUT] fetch of payouts to report failed: %v", err)
			return
		}
		for _, p := range payouts {
			if err := w.payments.RecordPayout(ctx, p); err != nil {
				log.Printf("[PAYMENT PAYOUT] payout %s of payment %s: %v", p.ID, p.PaymentID, err)
				continue
			}
			if err := w.repo.SetReportedState(ctx, p.ID, p.Status); err != nil {
				log.Printf("[PAYMENT PAYOUT] payout %s: %v", p.ID, err)
			}
		}
		if len(payouts) < w.Batch || payouts[len(payouts)-1].ID == after {
			return // the last page, or the same page again
		}
		after = payouts[len(payouts)-1].ID
	}
}
