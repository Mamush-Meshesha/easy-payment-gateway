package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"payment-gateway/dispute-service/internal/domain"
)

// defaultResponseDays is the time to answer a dispute of a payment whose scheme
// is not in routing-service's catalog.
const defaultResponseDays = 7

type DisputeOrchestrator struct {
	repo     domain.DisputeRepository
	ledger   domain.LedgerClient
	payments domain.PaymentClient
	schemes  domain.SchemeClient
}

func NewDisputeOrchestrator(repo domain.DisputeRepository, ledger domain.LedgerClient, payments domain.PaymentClient, schemes domain.SchemeClient) *DisputeOrchestrator {
	return &DisputeOrchestrator{repo: repo, ledger: ledger, payments: payments, schemes: schemes}
}

// HandleIncomingDispute opens a dispute of a payment and holds its amount from
// the merchant. The payment decides who is disputed and what is held; a request
// that says otherwise is refused. The scheme decides how long the merchant has.
func (o *DisputeOrchestrator) HandleIncomingDispute(merchantID, paymentID uuid.UUID, environment string, amount int64, currency string, reason domain.DisputeReason) (*domain.Dispute, error) {
	if environment != "LIVE" {
		return nil, domain.ErrNotLive
	}
	t, err := o.payments.DisputeTerms(paymentID, amount)
	if err != nil {
		return nil, err
	}
	if t.MerchantID != merchantID || t.Environment != environment || t.Currency != currency {
		return nil, fmt.Errorf("%w: it is not this merchant's payment in %s", domain.ErrNotDisputable, currency)
	}
	scheme, days, err := o.schemes.DisputeRules(t)
	if err != nil {
		// The dispute must not be lost over this.
		if !errors.Is(err, domain.ErrNoSchemeRules) {
			log.Printf("[DISPUTE] payment %s: scheme rules: %v", paymentID, err)
		}
		scheme, days = "", defaultResponseDays
	}
	d := &domain.Dispute{
		ID: uuid.Must(uuid.NewV7()), PaymentID: paymentID, MerchantID: merchantID, Environment: environment,
		Amount: amount, Currency: currency, Reason: reason, Status: domain.DisputeStatusNeedsResponse,
		DueBy: time.Now().AddDate(0, 0, days), Scheme: scheme,
		HoldAmount: t.HoldAmount, HoldCurrency: t.HoldCurrency, FxRate: t.FxRate, MoneyState: domain.MoneyPending,
	}
	if err := o.repo.CreateDispute(d); err != nil {
		return nil, fmt.Errorf("failed to create dispute: %w", err)
	}
	o.settleOrLater(d)
	return d, nil
}

// SubmitEvidence transitions the dispute to UNDER_REVIEW
func (o *DisputeOrchestrator) SubmitEvidence(disputeID uuid.UUID, fileName, s3Key, mimeType string) (*domain.Evidence, error) {
	moved, err := o.repo.TransitionStatus(disputeID, domain.OpenStatuses, domain.DisputeStatusUnderReview)
	if err != nil {
		return nil, fmt.Errorf("failed to update dispute status: %w", err)
	}
	if !moved {
		return nil, domain.ErrInvalidState
	}
	evidence := &domain.Evidence{
		ID:        uuid.Must(uuid.NewV7()),
		DisputeID: disputeID,
		FileName:  fileName,
		S3Key:     s3Key,
		MimeType:  mimeType,
	}
	if err := o.repo.AddEvidence(evidence); err != nil {
		return nil, fmt.Errorf("failed to add evidence: %w", err)
	}
	return evidence, nil
}

// AcceptDispute means the merchant agrees with the chargeback.
func (o *DisputeOrchestrator) AcceptDispute(disputeID uuid.UUID) error {
	return o.decide(disputeID, domain.OpenStatuses, domain.DisputeStatusAccepted)
}

// ResolveDispute stores the scheme's decision.
func (o *DisputeOrchestrator) ResolveDispute(disputeID uuid.UUID, won bool) error {
	to := domain.DisputeStatusLost
	if won {
		to = domain.DisputeStatusWon
	}
	return o.decide(disputeID, domain.OpenStatuses, to)
}

// decide ends a dispute once (concurrent decisions cannot both count) and moves its money.
func (o *DisputeOrchestrator) decide(disputeID uuid.UUID, from []domain.DisputeStatus, to domain.DisputeStatus) error {
	moved, err := o.repo.TransitionStatus(disputeID, from, to)
	if err != nil {
		return err
	}
	if !moved {
		return domain.ErrInvalidState
	}
	d, err := o.repo.GetDispute(disputeID)
	if err != nil {
		return err
	}
	if d.MoneyState == domain.MoneyLegacy {
		d.MoneyState, d.HoldAmount, d.HoldCurrency = domain.MoneyHeld, d.Amount, d.Currency
		if err := o.repo.UpdateMoney(d); err != nil {
			return err
		}
	}
	o.settleOrLater(d)
	return nil
}

// settleOrLater moves the money now; what fails is tried again by SettleMoney.
func (o *DisputeOrchestrator) settleOrLater(d *domain.Dispute) {
	if err := o.settle(d); err != nil {
		log.Printf("[DISPUTE] %s: money is %s, will try again: %v", d.ID, d.MoneyState, err)
	}
}

// settle moves a dispute's money as far as it can: hold it, and once decided
// release it to the merchant or pay it back.
func (o *DisputeOrchestrator) settle(d *domain.Dispute) error {
	if d.MoneyState == domain.MoneyPending {
		if d.Status == domain.DisputeStatusWon {
			return o.setMoney(d, domain.MoneyClosed) // nothing was held
		}
		// Priced again at each try: the rate and the balance move.
		t, err := o.payments.DisputeTerms(d.PaymentID, d.Amount)
		if err != nil {
			return err
		}
		if !t.Covered {
			return domain.ErrInsufficientFunds
		}
		d.HoldAmount, d.HoldCurrency, d.FxRate = t.HoldAmount, t.HoldCurrency, t.FxRate
		if err := o.setMoney(d, domain.MoneyHolding); err != nil {
			return err
		}
	}
	if d.MoneyState == domain.MoneyHolding {
		err := o.ledger.Hold(d)
		if errors.Is(err, domain.ErrInsufficientFunds) {
			if serr := o.setMoney(d, domain.MoneyPending); serr != nil {
				return serr
			}
		}
		if err != nil {
			return err
		}
		if err := o.setMoney(d, domain.MoneyHeld); err != nil {
			return err
		}
	}
	if d.MoneyState != domain.MoneyHeld || d.Status.Open() {
		return nil
	}
	move := o.ledger.Reverse
	if d.Status == domain.DisputeStatusWon {
		move = o.ledger.Release
	}
	if err := move(d); err != nil {
		return err
	}
	return o.setMoney(d, domain.MoneyClosed)
}

func (o *DisputeOrchestrator) setMoney(d *domain.Dispute, to domain.MoneyState) error {
	before := d.MoneyState
	d.MoneyState = to
	if err := o.repo.UpdateMoney(d); err != nil {
		d.MoneyState = before
		return err
	}
	return nil
}

// SettleMoney goes on with the disputes whose money did not move yet.
func (o *DisputeOrchestrator) SettleMoney(limit int) error {
	disputes, err := o.repo.ListUnsettled(limit)
	if err != nil {
		return err
	}
	for _, d := range disputes {
		o.settleOrLater(d)
	}
	return nil
}

// ExpireOverdueDisputes forfeits disputes the merchant did not answer in time.
func (o *DisputeOrchestrator) ExpireOverdueDisputes(ctx context.Context) (int, error) {
	disputes, err := o.repo.GetDisputesByStatus(domain.DisputeStatusNeedsResponse)
	if err != nil {
		return 0, err
	}
	expired := 0
	now := time.Now()
	for _, d := range disputes {
		if !now.After(d.DueBy) {
			continue
		}
		log.Printf("[DISPUTE] Dispute %s overdue (due %s). Auto-forfeiting to LOST.", d.ID, d.DueBy)
		err := o.decide(d.ID, []domain.DisputeStatus{domain.DisputeStatusNeedsResponse}, domain.DisputeStatusLost)
		if err != nil {
			log.Printf("[ERROR] Failed to update overdue dispute %s: %v", d.ID, err)
			continue
		}
		expired++
	}
	return expired, nil
}

// GenerateEvidenceUploadURL simulates creating an S3 presigned PUT URL for uploading evidence
func (o *DisputeOrchestrator) GenerateEvidenceUploadURL(disputeID uuid.UUID, fileName, mimeType string) (uploadURL, s3Key string, expiresIn int) {
	cleanName := strings.ReplaceAll(fileName, " ", "_")
	s3Key = fmt.Sprintf("disputes/%s/%s_%s", disputeID, uuid.New().String()[:8], cleanName)
	uploadURL = fmt.Sprintf("https://s3.amazonaws.com/paymentgateway-evidence-vault/%s", s3Key)
	expiresIn = 900 // 15 minutes
	return uploadURL, s3Key, expiresIn
}
