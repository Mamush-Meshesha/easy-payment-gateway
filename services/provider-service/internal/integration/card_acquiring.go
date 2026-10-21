package integration

import (
	"context"
	"fmt"
	"log"

	"github.com/google/uuid"
	"payment-gateway/provider-service/internal/domain"
)

// CardAcquiringAdapter interfaces with card networks (Visa, Mastercard, EthSwitch)
// to authorize and capture vaulted card payments.
type CardAcquiringAdapter struct {
	acquirerName string
}

func NewCardAcquiringAdapter(acquirerName string) domain.ProviderAdapter {
	if acquirerName == "" {
		acquirerName = "GlobalCardAcquirer"
	}
	return &CardAcquiringAdapter{acquirerName: acquirerName}
}

func (a *CardAcquiringAdapter) InitiatePayment(ctx context.Context, paymentID string, amount int64, currency string, environment string) (string, error) {
	log.Printf("[%s] Authorizing Card Payment: ID=%s, Amount=%d, Currency=%s (Env: %s)",
		a.acquirerName, paymentID, amount, currency, environment)

	// Amount validation
	if amount <= 0 {
		return "FAILED", fmt.Errorf("invalid card charge amount: %d", amount)
	}

	// In production, this calls Visa Direct / CyberSource / Stripe Acquiring API
	// using the detokenized PAN from vault-service over mTLS.
	authCode := fmt.Sprintf("AUTH_%s", uuid.New().String()[:8])
	log.Printf("[%s] Authorization successful for Payment %s: AuthCode=%s", a.acquirerName, paymentID, authCode)

	return "SUCCESS", nil
}

func (a *CardAcquiringAdapter) InitiateRefund(ctx context.Context, refundID string, amount int64, currency string, environment string) (string, error) {
	log.Printf("[%s] Card Refund Issued: RefundID=%s, Amount=%d %s",
		a.acquirerName, refundID, amount, currency)

	return "SUCCESS", nil
}
