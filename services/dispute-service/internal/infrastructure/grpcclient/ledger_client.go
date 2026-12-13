package grpcclient

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	"payment-gateway/dispute-service/internal/domain"
	grpcauth "payment-gateway/go-grpc-auth"
	pbLedger "payment-gateway/ledger-service/proto"
)

var (
	caCert     = os.Getenv("MTLS_CA_CERT")
	clientCert = os.Getenv("MTLS_SERVER_CERT")
	clientKey  = os.Getenv("MTLS_SERVER_KEY")
)

const ledgerTimeout = 10 * time.Second

type LedgerClientImpl struct {
	client pbLedger.LedgerServiceClient
}

func NewLedgerClient(target string) (*LedgerClientImpl, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &LedgerClientImpl{client: pbLedger.NewLedgerServiceClient(conn)}, nil
}

// System account groups (ledger-service resolves them per currency).
const (
	groupHold     = "DISPUTE_HOLD"
	groupProvider = "PROVIDER_RECEIVABLE"
	groupFX       = "FX_POSITION" // where the two currencies of a cross-border payment meet
)

// Chargebacks only exist for real payments, so dispute entries are always LIVE.
const disputeEnvironment = "LIVE"

// merchantPayableAccount resolves the disputed merchant's own payable account.
// No fallback: moving a shared placeholder account would hold or release
// another merchant's money.
func (c *LedgerClientImpl) merchantPayableAccount(ctx context.Context, merchantID uuid.UUID, currency string) (string, error) {
	if merchantID == uuid.Nil {
		return "", fmt.Errorf("ledger: merchant ID required")
	}
	res, err := c.client.GetOrCreateMerchantAccount(ctx, &pbLedger.GetOrCreateMerchantAccountRequest{
		MerchantId:   merchantID.String(),
		Currency:     currency,
		Environment:  disputeEnvironment,
		AccountGroup: "MERCHANT_PAYABLE",
	})
	if err != nil {
		return "", fmt.Errorf("ledger: merchant account: %w", err)
	}
	if res.AccountId == "" {
		return "", fmt.Errorf("ledger: merchant account not returned")
	}
	return res.AccountId, nil
}

func group(g string) *pbLedger.JournalLineRequest {
	return &pbLedger.JournalLineRequest{AccountGroup: g}
}

// move posts amount from the debited to the credited account, once per dispute and reference type.
func (c *LedgerClientImpl) move(ctx context.Context, refType string, d *domain.Dispute, currency string, amount int64, debit, credit *pbLedger.JournalLineRequest) error {
	debit.Direction, debit.Amount, credit.Direction, credit.Amount = "DEBIT", amount, "CREDIT", amount
	res, err := c.client.RecordJournalEntry(ctx, &pbLedger.RecordJournalEntryRequest{
		ReferenceType: refType, ReferenceId: d.ID.String(), Currency: currency, Environment: disputeEnvironment,
		Lines: []*pbLedger.JournalLineRequest{debit, credit},
	})
	switch {
	case err != nil:
		return err
	case res.InsufficientFunds:
		return domain.ErrInsufficientFunds
	case !res.Success:
		return fmt.Errorf("ledger error: %s", res.Error)
	}
	return nil
}

// Hold moves the hold from the merchant's payable balance into dispute hold.
func (c *LedgerClientImpl) Hold(d *domain.Dispute) error {
	ctx, cancel := context.WithTimeout(context.Background(), ledgerTimeout)
	defer cancel()
	merchant, err := c.merchantPayableAccount(ctx, d.MerchantID, d.HoldCurrency)
	if err != nil {
		return err
	}
	return c.move(ctx, "DISPUTE_FREEZE", d, d.HoldCurrency, d.HoldAmount,
		&pbLedger.JournalLineRequest{AccountId: merchant, NoOverdraft: true}, group(groupHold))
}

// Release returns the hold to the merchant (dispute won).
func (c *LedgerClientImpl) Release(d *domain.Dispute) error {
	ctx, cancel := context.WithTimeout(context.Background(), ledgerTimeout)
	defer cancel()
	merchant, err := c.merchantPayableAccount(ctx, d.MerchantID, d.HoldCurrency)
	if err != nil {
		return err
	}
	return c.move(ctx, "DISPUTE_RELEASE", d, d.HoldCurrency, d.HoldAmount, group(groupHold), &pbLedger.JournalLineRequest{AccountId: merchant})
}

// Reverse pays the disputed amount back out through the provider (dispute lost):
// the provider nets the chargeback, reducing what it owes the platform. For a
// cross-border payment the hold goes to the platform's FX position, and the
// payer's amount comes out of it.
func (c *LedgerClientImpl) Reverse(d *domain.Dispute) error {
	ctx, cancel := context.WithTimeout(context.Background(), ledgerTimeout)
	defer cancel()
	if !d.CrossBorder() {
		return c.move(ctx, "DISPUTE_REVERSAL", d, d.Currency, d.Amount, group(groupHold), group(groupProvider))
	}
	if err := c.move(ctx, "DISPUTE_REVERSAL_FX", d, d.HoldCurrency, d.HoldAmount, group(groupHold), group(groupFX)); err != nil {
		return err
	}
	return c.move(ctx, "DISPUTE_REVERSAL", d, d.Currency, d.Amount, group(groupFX), group(groupProvider))
}
