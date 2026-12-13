package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"payment-gateway/payment-service/internal/domain"

	"github.com/google/uuid"
)

// ReturnToPayer returns the full amount of a payment whose payout failed for
// good, through the rail that collected it. Each call takes the steps it can and
// stores where it got to, so the worker calls it until the payment is RETURNED:
//
//  1. claim: RETURN_PENDING, after which no payout can start;
//  2. ledger: the merchant's credit is taken back, the payer is owed the amount;
//  3. provider: a refund, stored before it is sent and never sent twice;
//  4. ledger: the debt to the payer is cleared, RETURNED.
//
// A refund without an answer is only asked about, never repeated.
func (o *PaymentOrchestratorImpl) ReturnToPayer(ctx context.Context, paymentID uuid.UUID) error {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return err
	}
	legs, err := o.repo.GetPaymentLegs(ctx, p.ID)
	if err != nil {
		return err
	}
	byLeg := make(map[string]domain.PaymentLeg, len(legs))
	for _, l := range legs {
		byLeg[l.Leg] = l
	}

	if p.SettlementStatus == domain.SettlementFailed {
		if byLeg[domain.LegPayout].Status != domain.LegFailed || p.ReturnAt == nil || p.ReturnAt.After(time.Now()) {
			return nil // nothing to return, or not yet
		}
		p.SettlementStatus = domain.SettlementReturnPending
		p.ReturnFxResult = o.returnFXResult(ctx, p, byLeg[domain.LegSettlement].Amount)
		if err := o.repo.UpdatePaymentState(ctx, p, nil, nil); err != nil {
			return fmt.Errorf("payment %s: start return: %w", p.ID, err) // e.g. a payout started first
		}
	}
	if p.SettlementStatus != domain.SettlementReturnPending {
		return nil
	}
	if p.ProviderID == nil {
		return fmt.Errorf("payment %s cannot be returned: it has no provider", p.ID)
	}

	back, started := byLeg[domain.LegReturn]
	if started && back.Status == domain.LegPending {
		res, err := o.provider.QueryRefundStatus(ctx, returnRefundID(p), *p.ProviderID, back.ExternalRef, p.Environment)
		if err != nil {
			return fmt.Errorf("payment %s: return status: %w", p.ID, err)
		}
		return o.applyReturn(ctx, p, res.IfNeverArrived(back.StartedAt, back.ExternalRef))
	}

	if err := o.ledger.RecordReturnOwed(ctx, p.ID); err != nil {
		return fmt.Errorf("payment %s: book return: %w", p.ID, err)
	}
	p.ReturnAttempt++
	p.RecordLeg(domain.PaymentLeg{Leg: domain.LegReturn, Status: domain.LegPending, ProviderCode: p.PaymentMethod, Amount: p.Amount, Currency: p.Currency, NewAttempt: true})
	if err := o.repo.UpdatePaymentState(ctx, p, nil, nil); err != nil {
		return fmt.Errorf("payment %s: store return %d: %w", p.ID, p.ReturnAttempt, err)
	}
	res, err := o.provider.InitiateRefund(ctx, returnRefundID(p), *p.ProviderID, p.Amount, p.Currency, p.CollectionRef(), p.Environment)
	if err != nil {
		return fmt.Errorf("payment %s: return %d has no answer, will ask: %w", p.ID, p.ReturnAttempt, err)
	}
	return o.applyReturn(ctx, p, res)
}

// applyReturn stores the provider's answer to the current return attempt.
func (o *PaymentOrchestratorImpl) applyReturn(ctx context.Context, p *domain.Payment, res domain.ProviderResult) error {
	now := time.Now()
	leg := domain.PaymentLeg{Leg: domain.LegReturn, Status: domain.LegPending, ExternalRef: res.ExternalRef, CostAmount: res.Fee, CostCurrency: p.Currency}
	var event *domain.OutboxEvent
	switch res.Status {
	case "SUCCESS", "COMPLETED", "REFUNDED":
		if err := o.ledger.RecordReturnPaid(ctx, p.ID); err != nil {
			// Keep the reference; the provider is asked, and the return booked, again later.
			p.RecordLeg(leg)
			if uerr := o.repo.UpdatePaymentState(ctx, p, nil, nil); uerr != nil {
				log.Printf("[RETURN] payment %s: reference %q not stored: %v", p.ID, res.ExternalRef, uerr)
			}
			return fmt.Errorf("payment %s: returned, but not booked yet: %w", p.ID, err)
		}
		leg.Status, leg.CompletedAt = domain.LegCompleted, &now
		p.SettlementStatus, p.RefundedAmount, p.ReturnAt = domain.SettlementReturned, p.Amount, nil
		event = p.SettlementEvent(domain.EventReturned)
	case "FAILED":
		leg.Status, leg.CompletedAt = domain.LegFailed, &now
		if p.ReturnAttempt <= p.PayoutRetries {
			next := now.Add(p.RetrySpacing())
			p.ReturnAt = &next
			log.Printf("[RETURN] payment %s: refund %d refused, next at %s", p.ID, p.ReturnAttempt, next.Format(time.RFC3339))
		} else {
			p.SettlementStatus, p.ReturnAt = domain.SettlementReturnFailed, nil
			log.Printf("[RETURN] CRITICAL payment %s: every refund was refused; the payer is still owed %d %s", p.ID, p.Amount, p.Currency)
		}
	}
	p.RecordLeg(leg)
	return o.repo.UpdatePaymentState(ctx, p, nil, event)
}

// manualReturn is the partner of a return that was paid at a bank by hand.
const manualReturn = "BANK"

func (o *PaymentOrchestratorImpl) ResolveReturn(ctx context.Context, paymentID uuid.UUID, environment, bankReference string) (*domain.Payment, error) {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, environment)
	if err != nil {
		return nil, err
	}
	if p.SettlementStatus != domain.SettlementReturnFailed {
		return nil, fmt.Errorf("%w: the payment has no failed return", domain.ErrInvalidState)
	}
	now := time.Now()
	if bankReference == "" {
		// The worker sends it; refused again, it is RETURN_FAILED again.
		p.SettlementStatus, p.ReturnAt = domain.SettlementReturnPending, &now
		return p, o.repo.UpdatePaymentState(ctx, p, nil, nil)
	}
	if err := o.ledger.RecordReturnPaid(ctx, p.ID); err != nil { // repeating it is harmless
		return nil, fmt.Errorf("payment %s: book the return: %w", p.ID, err)
	}
	p.RecordLeg(domain.PaymentLeg{Leg: domain.LegReturn, Status: domain.LegCompleted, ProviderCode: manualReturn, ExternalRef: bankReference,
		Amount: p.Amount, Currency: p.Currency, CompletedAt: &now, NewAttempt: true})
	p.SettlementStatus, p.RefundedAmount, p.ReturnAt = domain.SettlementReturned, p.Amount, nil
	return p, o.repo.UpdatePaymentState(ctx, p, nil, p.SettlementEvent(domain.EventReturned))
}

// returnRefundID is the same for the same attempt, so a repeated request is the same refund.
func returnRefundID(p *domain.Payment) uuid.UUID {
	return uuid.NewSHA1(p.ID, []byte(fmt.Sprintf("return.%d", p.ReturnAttempt)))
}

// returnFXResult prices the currency risk of the return for treasury. The
// payer's money does not wait for a rate: without one the result is unknown.
func (o *PaymentOrchestratorImpl) returnFXResult(ctx context.Context, p *domain.Payment, credit int64) *int64 {
	if o.fx == nil || credit <= 0 {
		return nil
	}
	q, err := o.fx.LockRate(ctx, domain.FXRequest{CorridorID: p.CorridorID, Environment: p.Environment, Source: p.SettlementCurrency, Target: p.Currency, Amount: credit})
	if err != nil {
		log.Printf("[RETURN] payment %s: no rate for the FX result: %v", p.ID, err)
		return nil
	}
	result := p.FXResultOfReturn(q.ConvertedAmount)
	return &result
}
