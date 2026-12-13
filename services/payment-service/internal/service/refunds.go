package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"payment-gateway/payment-service/internal/domain"

	"github.com/google/uuid"
)

// WithSettlement tells the orchestrator which part of a merchant's balance is
// owed to cross-border payouts. Cross-border refunds need it.
func WithSettlement(r domain.SettlementRepository) Option {
	return func(o *PaymentOrchestratorImpl) { o.settlement = r }
}

// RefundForMerchant refunds a payment for a merchant the caller has already
// authenticated (by API key, or by a verified dashboard session over mTLS).
// The payer always gets the payment's currency. A cross-border refund is paid
// for from the merchant's settlement currency balance at today's rate: that
// money is held before the provider is asked, and given back if it refuses.
func (o *PaymentOrchestratorImpl) RefundForMerchant(ctx context.Context, merchantID uuid.UUID, env string, req *domain.RefundRequest, payloadHash string) (*domain.RefundResponse, error) {
	req.Environment = env

	// A repeated request gets its refund back, whatever is left to refund now.
	idem, err := o.repo.GetIdempotencyKey(ctx, merchantID, req.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("idempotency check: %w", err)
	}
	if idem != nil {
		if idem.PayloadHash != payloadHash {
			return nil, domain.ErrIdempotencyMismatch
		}
		ref, err := o.repo.GetRefundByKey(ctx, merchantID, req.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("idempotent refund: %w", err)
		}
		if ref != nil {
			return refundResponse(ref, "Idempotent response"), nil
		}
	}

	p, quote, err := o.refundable(ctx, merchantID, env, req.PaymentID, req.Amount)
	if err != nil {
		return nil, err
	}
	ref := &domain.Refund{
		ID: domain.RefundID(), PaymentID: p.ID, MerchantID: merchantID, Environment: env, Amount: req.Amount, Currency: p.Currency,
		Status: domain.RefundStateRequested, Reason: req.Reason, IdempotencyKey: req.IdempotencyKey, Version: 1,
	}
	if p.IsCrossBorder {
		if !quote.Covered {
			return nil, domain.ErrRefundNotCovered
		}
		if req.MaxMerchantAmount > 0 && quote.MerchantAmount > req.MaxMerchantAmount {
			return nil, fmt.Errorf("%w: it costs %d %s now", domain.ErrRefundCost, quote.MerchantAmount, quote.MerchantCurrency)
		}
		ref.MerchantAmount, ref.MerchantCurrency, ref.FxRate = quote.MerchantAmount, quote.MerchantCurrency, quote.FxRate
	}

	p.RefundedAmount += req.Amount // reserved on the payment; released if the refund fails
	stored, err := o.repo.CreateRefundWithIdempotency(ctx, ref,
		&domain.RefundStateHistory{ID: domain.RefundID(), RefundID: ref.ID, ToStatus: domain.RefundStateRequested, Reason: "Initial refund request"},
		&domain.IdempotencyKey{ID: domain.RefundID(), MerchantID: merchantID, IdempotencyKey: req.IdempotencyKey, Status: "PROCESSING"}, payloadHash, p)
	switch {
	case errors.Is(err, domain.ErrIdempotentHit):
		return refundResponse(stored, "Idempotent response"), nil
	case errors.Is(err, domain.ErrIdempotencyMismatch):
		return nil, domain.ErrIdempotencyMismatch
	case err != nil:
		return nil, fmt.Errorf("failed to create refund: %w", err)
	}
	reason, err := o.sendRefund(ctx, p, ref)
	if err != nil {
		// Stored: the refund worker goes on from here.
		log.Printf("[REFUND] %v", err)
	}
	return refundResponse(ref, reason), nil
}

func refundResponse(r *domain.Refund, reason string) *domain.RefundResponse {
	return &domain.RefundResponse{
		RefundID: r.ID, Status: r.Status, Reason: reason,
		MerchantAmount: r.MerchantAmount, MerchantCurrency: r.MerchantCurrency, FxRate: r.FxRate,
	}
}

func (o *PaymentOrchestratorImpl) QuoteRefund(ctx context.Context, merchantID uuid.UUID, env string, paymentID uuid.UUID, amount int64) (*domain.RefundQuote, error) {
	_, q, err := o.refundable(ctx, merchantID, env, paymentID, amount)
	return q, err
}

// refundable loads the merchant's payment, checks that the amount can be
// refunded now, and prices it.
func (o *PaymentOrchestratorImpl) refundable(ctx context.Context, merchantID uuid.UUID, env string, paymentID uuid.UUID, amount int64) (*domain.Payment, *domain.RefundQuote, error) {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, env)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get payment: %w", err)
	}
	if p.MerchantID != merchantID {
		return nil, nil, domain.ErrPaymentNotFound // the same as one that does not exist
	}
	if err := disputable(p, amount); err != nil {
		return nil, nil, err
	}
	if p.IsCrossBorder && p.SettlementStatus != domain.SettlementPaidOut {
		// Until then the credit is owed to the payout, or goes back to the payer by itself.
		return nil, nil, fmt.Errorf("%w: a cross-border payment can be refunded once it is paid out to you", domain.ErrInvalidState)
	}
	if !p.IsCrossBorder {
		return p, &domain.RefundQuote{MerchantAmount: amount, MerchantCurrency: p.Currency, Covered: true}, nil
	}
	q, err := o.priceInMerchantCurrency(ctx, p, amount)
	return p, q, err
}

// disputable checks that the amount of a collected payment can still go back to its payer.
func disputable(p *domain.Payment, amount int64) error {
	if p.Status != domain.StateSucceeded {
		return fmt.Errorf("%w: the payment is %s", domain.ErrInvalidState, p.Status)
	}
	if left := p.Amount - p.RefundedAmount; amount <= 0 || amount > left {
		return fmt.Errorf("%w: requested %d but only %d is refundable", domain.ErrRefundAmount, amount, left)
	}
	return nil
}

// priceInMerchantCurrency converts an amount of the payment's currency to what
// it costs the merchant now, and compares that to the merchant's free balance.
func (o *PaymentOrchestratorImpl) priceInMerchantCurrency(ctx context.Context, p *domain.Payment, amount int64) (*domain.RefundQuote, error) {
	q := &domain.RefundQuote{MerchantAmount: amount, MerchantCurrency: p.Currency}
	if p.IsCrossBorder {
		if o.fx == nil {
			return nil, domain.ErrCrossBorderUnavailable
		}
		rate, err := o.fx.LockRate(ctx, domain.FXRequest{CorridorID: p.CorridorID, Environment: p.Environment, Source: p.SettlementCurrency, Target: p.Currency, Amount: p.SettlementAmount})
		if err != nil {
			return nil, err
		}
		q.MerchantCurrency, q.FxRate = p.SettlementCurrency, rate.Rate
		if q.MerchantAmount, err = domain.CostInMerchantCurrency(amount, p.Currency, p.SettlementCurrency, rate.Rate); err != nil {
			return nil, err
		}
	}
	free, err := o.freeBalance(ctx, p.MerchantID, p.Environment, q.MerchantCurrency)
	if err != nil {
		return nil, err
	}
	q.Covered = free >= q.MerchantAmount
	return q, nil
}

// freeBalance is the merchant's available balance less what is owed to payouts
// of cross-border payments.
func (o *PaymentOrchestratorImpl) freeBalance(ctx context.Context, merchantID uuid.UUID, env, currency string) (int64, error) {
	if o.settlement == nil {
		return 0, errors.New("settlement repository is not configured")
	}
	balances, err := o.ledger.GetBalances(ctx, merchantID, env, currency)
	if err != nil {
		return 0, fmt.Errorf("merchant balance: %w", err)
	}
	var free int64
	for _, b := range balances {
		if b.AccountGroup == "MERCHANT_PAYABLE" && b.Currency == currency {
			free += b.BalanceMinorUnits
		}
	}
	owed, err := o.settlement.OwedInBalance(ctx, merchantID, env, currency)
	if err != nil {
		return 0, fmt.Errorf("owed to payouts: %w", err)
	}
	return free - owed, nil
}

// sendRefund takes a REQUESTED refund to the provider: hold the merchant's
// money (cross-border), mark it as sent, send it, apply the answer.
func (o *PaymentOrchestratorImpl) sendRefund(ctx context.Context, p *domain.Payment, ref *domain.Refund) (string, error) {
	if p.ProviderID == nil {
		return o.setRefund(ctx, ref, domain.RefundStateFailed, "original payment has no provider", nil)
	}
	if ref.CrossBorder() {
		err := o.ledger.HoldRefund(ctx, ref)
		if errors.Is(err, domain.ErrInsufficientBalance) {
			return o.setRefund(ctx, ref, domain.RefundStateFailed, domain.ErrRefundNotCovered.Error(), nil)
		}
		if err != nil {
			return "Refund accepted", fmt.Errorf("refund %s waits for the ledger: %w", ref.ID, err)
		}
	}
	// From here on it counts as sent, and is only ever asked about.
	if reason, err := o.setRefund(ctx, ref, domain.RefundStatePending, "Sent to the provider", nil); err != nil {
		return reason, err
	}
	res, err := o.provider.InitiateRefund(ctx, ref.ID, *p.ProviderID, ref.Amount, ref.Currency, p.CollectionRef(), ref.Environment)
	if err != nil {
		return o.setRefund(ctx, ref, domain.RefundStateUnknown, "Provider timeout/error: "+err.Error(), nil)
	}
	return o.applyRefund(ctx, p, ref, res)
}

// applyRefund books the provider's answer and then stores it, so an answer that
// could not be booked is asked for again.
func (o *PaymentOrchestratorImpl) applyRefund(ctx context.Context, p *domain.Payment, ref *domain.Refund, res domain.ProviderResult) (string, error) {
	if res.ExternalRef != "" {
		ref.ProviderRefundID = &res.ExternalRef
	}
	switch res.Status {
	case "SUCCESS", "COMPLETED", "REFUNDED":
		if err := o.bookRefund(ctx, p, ref); err != nil {
			log.Printf("[REFUND] %s: paid but not booked yet: %v", ref.ID, err)
			return o.setRefund(ctx, ref, domain.RefundStateUnknown, "Ledger timeout after Provider success", nil)
		}
		return o.setRefund(ctx, ref, domain.RefundStateRefunded, "Refund completed successfully", refundEvent(p, ref))
	case "FAILED":
		if ref.CrossBorder() {
			if err := o.ledger.CancelRefund(ctx, ref); err != nil {
				log.Printf("[REFUND] %s: refused but the hold is not released yet: %v", ref.ID, err)
				return o.setRefund(ctx, ref, domain.RefundStateUnknown, "Ledger timeout after Provider refusal", nil)
			}
		}
		return o.setRefund(ctx, ref, domain.RefundStateFailed, "Provider rejected refund", failedRefundEvent(ref, "Provider rejected refund"))
	case "PENDING":
		return o.setRefund(ctx, ref, domain.RefundStateUnknown, "Provider reported PENDING", nil)
	default:
		return o.setRefund(ctx, ref, domain.RefundStateUnknown, "Provider returned unrecognized status: "+res.Status, nil)
	}
}

func (o *PaymentOrchestratorImpl) bookRefund(ctx context.Context, p *domain.Payment, ref *domain.Refund) error {
	if ref.CrossBorder() {
		return o.ledger.PayRefund(ctx, ref)
	}
	status, err := o.ledger.RecordRefundJournalEntry(ctx, p.MerchantID, ref.ID, p.ID, ref.Amount, ref.Currency, ref.Environment)
	if err == nil && status == "TIMEOUT" {
		err = errors.New("ledger timeout")
	}
	return err
}

// setRefund stores the refund's state. The provider's reference is stored too,
// also when the state stays the same.
func (o *PaymentOrchestratorImpl) setRefund(ctx context.Context, ref *domain.Refund, to domain.RefundState, reason string, event *domain.OutboxEvent) (string, error) {
	from := ref.Status
	var history *domain.RefundStateHistory
	if from != to {
		history = &domain.RefundStateHistory{ID: domain.RefundID(), RefundID: ref.ID, FromStatus: from, ToStatus: to, Reason: reason}
	}
	if to == domain.RefundStateFailed && event == nil {
		event = failedRefundEvent(ref, reason)
	}
	ref.Status = to
	if err := o.repo.UpdateRefundState(ctx, ref, history, event); err != nil {
		ref.Status = from
		return reason, fmt.Errorf("refund %s: store %s: %w", ref.ID, to, err)
	}
	return reason, nil
}

func refundEvent(p *domain.Payment, ref *domain.Refund) *domain.OutboxEvent {
	e := &domain.OutboxEvent{ID: domain.RefundID(), AggregateType: "Refund", AggregateID: ref.ID.String(), EventType: "refund.succeeded"}
	e.SetPayload(map[string]interface{}{
		"refundId": ref.ID, "paymentId": p.ID, "merchantId": p.MerchantID, "merchantReference": p.MerchantReference,
		"environment": ref.Environment, // webhook-service picks the LIVE or TEST endpoint by this
		"amount":      ref.Amount, "currency": ref.Currency, "status": "REFUNDED", "timestamp": time.Now().Format(time.RFC3339),
	})
	return e
}

func failedRefundEvent(ref *domain.Refund, reason string) *domain.OutboxEvent {
	e := &domain.OutboxEvent{ID: domain.RefundID(), AggregateType: "Refund", AggregateID: ref.ID.String(), EventType: "refund.failed"}
	e.SetPayload(map[string]interface{}{"refundId": ref.ID, "status": "FAILED", "reason": reason})
	return e
}

func (o *PaymentOrchestratorImpl) ResolveRefund(ctx context.Context, refundID uuid.UUID) error {
	ref, err := o.repo.GetRefundByID(ctx, refundID, "")
	if err != nil {
		return err
	}
	if ref.Status == domain.RefundStateRefunded || ref.Status == domain.RefundStateFailed {
		return nil
	}
	p, err := o.repo.GetPaymentByID(ctx, ref.PaymentID, "")
	if err != nil {
		return err
	}
	// Only a cross-border refund is certain to be unsent while REQUESTED: older
	// domestic ones were sent in that state.
	if ref.Status == domain.RefundStateRequested && ref.CrossBorder() {
		_, err := o.sendRefund(ctx, p, ref)
		return err
	}
	if p.ProviderID == nil {
		return fmt.Errorf("refund %s: the payment has no provider", ref.ID)
	}
	external := ""
	if ref.ProviderRefundID != nil {
		external = *ref.ProviderRefundID
	}
	res, err := o.provider.QueryRefundStatus(ctx, ref.ID, *p.ProviderID, external, ref.Environment)
	if err != nil {
		return fmt.Errorf("refund %s: status query: %w", ref.ID, err)
	}
	res = res.IfNeverArrived(ref.UpdatedAt, external)
	if res.Status != "SUCCESS" && res.Status != "FAILED" {
		return nil // still unknown
	}
	_, err = o.applyRefund(ctx, p, ref, res)
	return err
}

func (o *PaymentOrchestratorImpl) DisputeTerms(ctx context.Context, paymentID uuid.UUID, amount int64) (*domain.DisputeTerms, error) {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return nil, err
	}
	if err := disputable(p, amount); err != nil {
		return nil, err
	}
	if strings.HasPrefix(p.SettlementStatus, "RETURN") {
		return nil, fmt.Errorf("%w: the payment is going back to its payer", domain.ErrInvalidState)
	}
	hold, err := o.priceInMerchantCurrency(ctx, p, amount)
	if err != nil {
		return nil, err
	}
	return &domain.DisputeTerms{Payment: p, Hold: *hold}, nil
}
