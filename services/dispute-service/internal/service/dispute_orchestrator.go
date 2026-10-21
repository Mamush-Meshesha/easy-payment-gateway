package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"payment-gateway/dispute-service/internal/domain"
)

type DisputeOrchestrator struct {
	repo         domain.DisputeRepository
	ledgerClient domain.LedgerClient
}

func NewDisputeOrchestrator(repo domain.DisputeRepository, ledgerClient domain.LedgerClient) *DisputeOrchestrator {
	return &DisputeOrchestrator{
		repo:         repo,
		ledgerClient: ledgerClient,
	}
}

func (o *DisputeOrchestrator) HandleIncomingDispute(merchantID, paymentID uuid.UUID, amount int64, currency string, reason domain.DisputeReason) (*domain.Dispute, error) {
	dispute := &domain.Dispute{
		ID:         uuid.Must(uuid.NewV7()),
		PaymentID:  paymentID,
		MerchantID: merchantID,
		Amount:     amount,
		Currency:   currency,
		Reason:     reason,
		Status:     domain.DisputeStatusNeedsResponse,
		DueBy:      time.Now().Add(7 * 24 * time.Hour), // Merchant has 7 days to respond
	}

	if err := o.repo.CreateDispute(dispute); err != nil {
		return nil, fmt.Errorf("failed to create dispute: %w", err)
	}

	// Freeze funds in ledger (best-effort async; background sync worker reconciles)
	if o.ledgerClient != nil {
		if err := o.ledgerClient.FreezeDisputeFunds(merchantID, paymentID, amount, currency); err != nil {
			log.Printf("[WARN] Dispute %s created, but failed to freeze ledger funds: %v", dispute.ID, err)
		}
	}

	return dispute, nil
}

// SubmitEvidence transitions the dispute to UNDER_REVIEW
func (o *DisputeOrchestrator) SubmitEvidence(disputeID uuid.UUID, fileName, s3Key, mimeType string) (*domain.Evidence, error) {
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

	// Move status to under review
	if err := o.repo.UpdateDisputeStatus(disputeID, domain.DisputeStatusUnderReview); err != nil {
		return nil, fmt.Errorf("failed to update dispute status: %w", err)
	}

	return evidence, nil
}

// AcceptDispute means the merchant agrees with the chargeback, funds are immediately reversed.
func (o *DisputeOrchestrator) AcceptDispute(disputeID uuid.UUID) error {
	dispute, err := o.repo.GetDispute(disputeID)
	if err != nil {
		return err
	}

	if dispute.Status != domain.DisputeStatusNeedsResponse && dispute.Status != domain.DisputeStatusUnderReview {
		return fmt.Errorf("dispute cannot be accepted in state %s", dispute.Status)
	}

	if err := o.repo.UpdateDisputeStatus(disputeID, domain.DisputeStatusAccepted); err != nil {
		return err
	}

	// Reverse the frozen funds to the provider network (best-effort async)
	if o.ledgerClient != nil {
		if err := o.ledgerClient.ReverseDisputeFunds(dispute.MerchantID, dispute.PaymentID, dispute.Amount, dispute.Currency); err != nil {
			log.Printf("[WARN] Failed to reverse funds in ledger for dispute %s: %v", disputeID, err)
		}
	}

	return nil
}

// ResolveDispute is called (usually via webhook from Provider) when a dispute is won or lost.
func (o *DisputeOrchestrator) ResolveDispute(disputeID uuid.UUID, won bool) error {
	dispute, err := o.repo.GetDispute(disputeID)
	if err != nil {
		return err
	}

	if won {
		if err := o.repo.UpdateDisputeStatus(disputeID, domain.DisputeStatusWon); err != nil {
			return err
		}
		// Release funds back to merchant
		if o.ledgerClient != nil {
			if err := o.ledgerClient.ReleaseDisputeFunds(dispute.MerchantID, dispute.PaymentID, dispute.Amount, dispute.Currency); err != nil {
				log.Printf("[WARN] Failed to release funds in ledger for dispute %s: %v", disputeID, err)
			}
		}
		return nil
	} else {
		if err := o.repo.UpdateDisputeStatus(disputeID, domain.DisputeStatusLost); err != nil {
			return err
		}
		// Reverse funds to provider
		if o.ledgerClient != nil {
			if err := o.ledgerClient.ReverseDisputeFunds(dispute.MerchantID, dispute.PaymentID, dispute.Amount, dispute.Currency); err != nil {
				log.Printf("[WARN] Failed to reverse funds in ledger for dispute %s: %v", disputeID, err)
			}
		}
		return nil
	}
}

// ExpireOverdueDisputes auto-forfeits disputes where the 7-day response window passed
func (o *DisputeOrchestrator) ExpireOverdueDisputes(ctx context.Context) (int, error) {
	disputes, err := o.repo.GetDisputesByStatus(domain.DisputeStatusNeedsResponse)
	if err != nil {
		return 0, err
	}

	expiredCount := 0
	now := time.Now()
	for _, d := range disputes {
		if now.After(d.DueBy) {
			log.Printf("[DISPUTE] Dispute %s overdue (due %s). Auto-forfeiting to LOST.", d.ID, d.DueBy)
			if err := o.repo.UpdateDisputeStatus(d.ID, domain.DisputeStatusLost); err != nil {
				log.Printf("[ERROR] Failed to update overdue dispute %s: %v", d.ID, err)
				continue
			}
			if o.ledgerClient != nil {
				if err := o.ledgerClient.ReverseDisputeFunds(d.MerchantID, d.PaymentID, d.Amount, d.Currency); err != nil {
					log.Printf("[WARN] Failed to reverse funds for overdue dispute %s: %v", d.ID, err)
				}
			}
			expiredCount++
		}
	}
	return expiredCount, nil
}

// GenerateEvidenceUploadURL simulates creating an S3 presigned PUT URL for uploading evidence
func (o *DisputeOrchestrator) GenerateEvidenceUploadURL(disputeID uuid.UUID, fileName, mimeType string) (uploadURL, s3Key string, expiresIn int) {
	cleanName := strings.ReplaceAll(fileName, " ", "_")
	s3Key = fmt.Sprintf("disputes/%s/%s_%s", disputeID, uuid.New().String()[:8], cleanName)
	uploadURL = fmt.Sprintf("https://s3.amazonaws.com/paymentgateway-evidence-vault/%s", s3Key)
	expiresIn = 900 // 15 minutes
	return uploadURL, s3Key, expiresIn
}

func (o *DisputeOrchestrator) GetDisputesByStatus(status domain.DisputeStatus) ([]*domain.Dispute, error) {
	return o.repo.GetDisputesByStatus(status)
}
