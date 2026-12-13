package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
)

// WithCompliance checks payments with compliance-service before they are
// collected; without it LIVE payments are refused. A cross-border payment held
// for longer than rateHold is not collected: its exchange rate is too old.
func WithCompliance(c domain.ComplianceClient, rateHold time.Duration) Option {
	return func(o *PaymentOrchestratorImpl) { o.compliance, o.rateHold = c, rateHold }
}

const (
	unavailable  = "Payments are paused for a moment. Try again later."
	notAccepted  = "This payment was not accepted."
	rateTooOld   = "The exchange rate of this payment ended while it was being checked. Make a new payment."
	reviewStart  = "This payment is being checked"
	reviewPassed = "The check is finished"
)

// comply asks compliance-service about a payment that is priced and not yet collected.
func (o *PaymentOrchestratorImpl) comply(ctx context.Context, p *domain.Payment, payer domain.PayerDetails, reviewReason string) (*domain.ComplianceAnswer, error) {
	if o.compliance == nil {
		if p.Environment == "TEST" && reviewReason == "" {
			return &domain.ComplianceAnswer{Action: domain.ComplianceAllow}, nil
		}
		return nil, fmt.Errorf("compliance-service is not configured")
	}
	a, err := o.compliance.CheckPayment(ctx, p, payer, reviewReason)
	if err != nil {
		return nil, err
	}
	switch a.Action {
	case domain.ComplianceAllow, domain.ComplianceReview, domain.ComplianceRefuse:
		return a, nil
	}
	return nil, fmt.Errorf("compliance-service answered %q", a.Action)
}

// hold keeps a payment back until somebody decided on it.
func (o *PaymentOrchestratorImpl) hold(ctx context.Context, p *domain.Payment) error {
	return o.transitionState(ctx, p, domain.StateInReview, reviewStart, o.buildOutboxEvent(p, "PaymentStatusChanged"))
}

// withinLimit refuses an amount above what the merchant's verification allows.
// It returns what the payment must say about its payer.
func (o *PaymentOrchestratorImpl) withinLimit(ctx context.Context, req domain.LimitRequest) ([]string, error) {
	if o.compliance == nil {
		if req.Environment == "TEST" {
			return nil, nil
		}
		return nil, fmt.Errorf("compliance-service is not configured")
	}
	a, err := o.compliance.CheckLimit(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("limit check: %w", err)
	}
	if a.Refused != "" {
		return nil, &domain.ComplianceRefusal{Code: domain.CodeLimitExceeded, Message: a.Refused}
	}
	return a.PayerDetails, nil
}

// ResolveReview collects a held payment (release) or refuses it. A payment that
// is no longer held is left alone, so a decision can be sent again.
func (o *PaymentOrchestratorImpl) ResolveReview(ctx context.Context, paymentID uuid.UUID, release bool) (domain.PaymentState, error) {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return "", err
	}
	if p.Status != domain.StateInReview {
		return p.Status, nil
	}
	refuse := func(reason string) (domain.PaymentState, error) {
		err := o.transitionState(ctx, p, domain.StateFailed, reason, o.buildOutboxEvent(p, "PaymentStatusChanged"))
		return p.Status, err
	}
	if !release {
		return refuse(notAccepted)
	}
	if p.IsCrossBorder && time.Since(p.CreatedAt) > o.rateHold {
		return refuse(rateTooOld)
	}
	// The merchant and the risk rules may have changed while it was held.
	merchant, err := o.merchant.GetMerchantProfile(ctx, p.MerchantID)
	if err != nil {
		return p.Status, fmt.Errorf("merchant: %w", err)
	}
	if merchant.Status == "SUSPENDED" {
		return refuse(notAccepted)
	}
	action, reason, requires3ds, err := o.risk.CheckRisk(ctx, p)
	if err != nil {
		return p.Status, fmt.Errorf("risk: %w", err)
	}
	if action == "BLOCK" {
		log.Printf("[REVIEW] payment %s was released, but risk blocks it: %s", p.ID, reason)
		return refuse(notAccepted)
	}
	res, err := o.proceed(ctx, p, requires3ds || action == "CHALLENGE", reviewPassed)
	if err != nil {
		return p.Status, err
	}
	return res.Status, nil
}
