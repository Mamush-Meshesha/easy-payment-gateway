package grpcclient

import (
	"context"
	"fmt"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	pbLedger "payment-gateway/ledger-service/proto"
	pbMerchant "payment-gateway/payment-service/proto"
	"payment-gateway/settlement-service/internal/domain"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	caCert     = os.Getenv("MTLS_CA_CERT")
	clientCert = os.Getenv("MTLS_SERVER_CERT")
	clientKey  = os.Getenv("MTLS_SERVER_KEY")
)

// --- Ledger Client ---

type LedgerClientImpl struct {
	client pbLedger.LedgerServiceClient
}

func NewLedgerClient(target string) (domain.LedgerClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("grpc credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("failed to dial ledger service: %w", err)
	}
	return &LedgerClientImpl{client: pbLedger.NewLedgerServiceClient(conn)}, nil
}

// ledgerOK is the status ledger-service returns for ReserveFunds,
// ReleaseReservedFunds and CompleteSettlement; failures come back as gRPC errors.
const ledgerOK = "SUCCESS"

func (c *LedgerClientImpl) ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := c.client.ReserveFunds(ctx, &pbLedger.ReserveFundsRequest{
		MerchantId:  merchantID.String(),
		Environment: environment,
		Currency:    currency,
		Amount:      amount,
		ReferenceId: referenceID,
	})
	if err != nil {
		return ledgerCallError("ReserveFunds", err)
	}
	if resp.Status != ledgerOK {
		return fmt.Errorf("ledger ReserveFunds returned unexpected status: %s", resp.Status)
	}
	return nil
}

func (c *LedgerClientImpl) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := c.client.ReleaseReservedFunds(ctx, &pbLedger.ReleaseReservedFundsRequest{
		MerchantId:          merchantID.String(),
		Environment:         environment,
		Currency:            currency,
		Amount:              amount,
		OriginalReferenceId: referenceID,
	})
	if err != nil {
		return ledgerCallError("ReleaseReservedFunds", err)
	}
	if resp.Status != ledgerOK {
		return fmt.Errorf("ledger ReleaseReservedFunds returned unexpected status: %s", resp.Status)
	}
	return nil
}

func (c *LedgerClientImpl) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := c.client.CompleteSettlement(ctx, &pbLedger.CompleteSettlementRequest{
		MerchantId:          merchantID.String(),
		Environment:         environment,
		Currency:            currency,
		Amount:              amount,
		OriginalReferenceId: referenceID,
	})
	if err != nil {
		return ledgerCallError("CompleteSettlement", err)
	}
	if resp.Status != ledgerOK {
		return fmt.Errorf("ledger CompleteSettlement returned unexpected status: %s", resp.Status)
	}
	return nil
}

func (c *LedgerClientImpl) GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*domain.LedgerStatement, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := c.client.GetMerchantStatement(ctx, &pbLedger.GetMerchantStatementRequest{
		MerchantId: merchantID.String(), Environment: environment, Currency: currency,
		From: from.UTC().Format(time.RFC3339Nano), To: to.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return nil, fmt.Errorf("ledger GetMerchantStatement rpc failed: %w", err)
	}
	return &domain.LedgerStatement{
		Opening: r.OpeningBalance, Closing: r.ClosingBalance, PaymentsNet: r.PaymentsNet,
		PaymentsCount: r.PaymentsCount, Fees: r.Fees, Refunds: r.Refunds, Reserved: r.Reserved,
		Released: r.Released, PaidOut: r.PaidOut, Other: r.Other,
	}, nil
}

// ledgerCallError sorts a ledger RPC error: AlreadyExists means the reference
// was already posted (a retry, so success); FailedPrecondition and
// InvalidArgument are refusals (nothing moved); the rest is unknown.
func ledgerCallError(op string, err error) error {
	switch status.Code(err) {
	case codes.AlreadyExists:
		return nil
	case codes.FailedPrecondition, codes.InvalidArgument:
		return fmt.Errorf("%w: %s: %v", domain.ErrLedgerRefused, op, err)
	default:
		return fmt.Errorf("ledger %s rpc failed: %w", op, err)
	}
}

// --- Merchant Client ---

type MerchantClientImpl struct {
	client pbMerchant.MerchantServiceClient
}

func NewMerchantClient(target string) (domain.MerchantClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("grpc credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("failed to dial merchant service: %w", err)
	}
	return &MerchantClientImpl{client: pbMerchant.NewMerchantServiceClient(conn)}, nil
}

func (c *MerchantClientImpl) GetPayoutDestination(ctx context.Context, merchantID uuid.UUID, currency string) (*domain.PayoutDestination, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := c.client.GetPayoutDestination(ctx, &pbMerchant.GetPayoutDestinationRequest{
		MerchantId: merchantID.String(),
		Currency:   currency,
	})
	if err != nil {
		return nil, fmt.Errorf("merchant GetPayoutDestination rpc failed: %w", err)
	}
	return &domain.PayoutDestination{
		Method: resp.Method, Country: resp.Country, ProviderCode: resp.ProviderId,
		Account: resp.DestinationToken, Bank: resp.DestinationBank, AccountName: resp.AccountName,
	}, nil
}

func (c *MerchantClientImpl) ValidateApiKey(ctx context.Context, apiKey string) (uuid.UUID, string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.ValidateApiKey(ctx, &pbMerchant.ValidateApiKeyRequest{ApiKey: apiKey})
	if err != nil {
		return uuid.Nil, "", false, fmt.Errorf("merchant ValidateApiKey rpc failed: %w", err)
	}
	if !res.IsValid {
		return uuid.Nil, "", false, nil
	}
	id, err := uuid.Parse(res.MerchantId)
	if err != nil {
		return uuid.Nil, "", false, fmt.Errorf("invalid merchant id from merchant-service: %w", err)
	}
	return id, strings.ToUpper(res.Environment), true, nil
}

func (c *MerchantClientImpl) GetMerchantCountry(ctx context.Context, merchantID uuid.UUID) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.GetMerchant(ctx, &pbMerchant.GetMerchantRequest{MerchantId: merchantID.String()})
	if err != nil {
		return "", fmt.Errorf("merchant GetMerchant rpc failed: %w", err)
	}
	return strings.ToUpper(res.Country), nil
}
