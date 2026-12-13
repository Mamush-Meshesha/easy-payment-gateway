package grpcclient

import (
	"context"
	"fmt"
	"net/http"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	authpb "payment-gateway/go-grpc-auth/proto"
	pbLedger "payment-gateway/ledger-service/proto"
	"payment-gateway/payment-service/internal/domain"
	pbMerchant "payment-gateway/payment-service/proto"
	pbProvider "payment-gateway/provider-service/proto"
	pbRisk "payment-gateway/risk-service/proto"
	"time"
	"unicode/utf8"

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

// --- Merchant Client ---
type MerchantClientImpl struct {
	client pbMerchant.MerchantServiceClient
}

func NewMerchantClient(target string) (domain.MerchantClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &MerchantClientImpl{client: pbMerchant.NewMerchantServiceClient(conn)}, nil
}

func (c *MerchantClientImpl) ValidateApiKey(ctx context.Context, apiKey string) (bool, uuid.UUID, string, error) {
	res, err := c.client.ValidateApiKey(ctx, &pbMerchant.ValidateApiKeyRequest{ApiKey: apiKey})
	if err != nil {
		return false, uuid.Nil, "", err
	}
	if !res.IsValid {
		return false, uuid.Nil, "", nil
	}
	merchID, err := uuid.Parse(res.MerchantId)
	if err != nil {
		return false, uuid.Nil, "", fmt.Errorf("invalid merchant uuid from auth service: %v", err)
	}

	return true, merchID, res.Environment, nil
}

func (c *MerchantClientImpl) GetMerchantConfig(ctx context.Context, merchantID uuid.UUID) (domain.MerchantConfig, error) {
	req := &pbMerchant.GetMerchantConfigRequest{
		MerchantId: merchantID.String(),
	}
	res, err := c.client.GetMerchantConfig(ctx, req)
	if err != nil {
		return domain.MerchantConfig{}, err
	}

	config := domain.MerchantConfig{
		Version:               int(res.Version),
		FeeRouting:            res.FeeRouting,
		EnabledPaymentMethods: res.EnabledPaymentMethods,
	}
	return config, nil
}

func (c *MerchantClientImpl) GetMerchantName(ctx context.Context, merchantID uuid.UUID) (string, error) {
	profile, err := c.GetMerchantProfile(ctx, merchantID)
	if err != nil {
		return "", err
	}
	return profile.PublicName(), nil
}

func (c *MerchantClientImpl) GetMerchantProfile(ctx context.Context, merchantID uuid.UUID) (*domain.MerchantProfile, error) {
	req := &pbMerchant.GetMerchantRequest{
		MerchantId: merchantID.String(),
	}
	res, err := c.client.GetMerchant(ctx, req)
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
			return nil, domain.ErrMerchantNotFound
		}
		return nil, err
	}
	return &domain.MerchantProfile{
		ID:        merchantID,
		LegalName: res.LegalName,
		Status:    res.Status,

		DisplayName: res.DisplayName,
		LiveEnabled: res.LiveEnabled,
		KycTier:     res.KycTier,
		Country:     res.Country,
		TaxID:       res.TaxId,

		DefaultCurrency: res.DefaultCurrency,
	}, nil
}

// --- Risk Client ---
type RiskClientImpl struct {
	client pbRisk.RiskServiceClient
}

func NewRiskClient(target string) (domain.RiskClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &RiskClientImpl{client: pbRisk.NewRiskServiceClient(conn)}, nil
}

func (c *RiskClientImpl) CheckRisk(ctx context.Context, p *domain.Payment) (string, string, bool, error) {
	req := &pbRisk.CheckRiskRequest{
		PaymentId:     p.ID.String(),
		MerchantId:    p.MerchantID.String(),
		Amount:        p.Amount,
		Currency:      p.Currency,
		CustomerId:    p.CustomerID,
		IpAddress:     p.IPAddress,
		PaymentMethod: p.PaymentMethod,
		Environment:   p.Environment,
	}
	res, err := c.client.CheckRisk(ctx, req)
	if err != nil {
		return "", "", false, err
	}
	// Note: res.EvaluationStatus could be UNAVAILABLE
	if res.EvaluationStatus != "SUCCESS" {
		return "", "", false, fmt.Errorf("risk evaluation failed with status: %s", res.EvaluationStatus)
	}
	return res.Action, res.Reason, res.Requires_3Ds, nil
}

// --- Provider Client ---
type ProviderClientImpl struct {
	client pbProvider.ProviderServiceClient
}

func NewProviderClient(target string) (*ProviderClientImpl, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &ProviderClientImpl{client: pbProvider.NewProviderServiceClient(conn)}, nil
}

// VerifyCallback hands a callback to the provider's adapter. No answer from
// provider-service means "not now", so the provider delivers it again.
func (c *ProviderClientImpl) VerifyCallback(ctx context.Context, provider string, body []byte, headers http.Header, rawQuery string) (domain.VerifiedCallback, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	flat := make(map[string]string, len(headers))
	for k := range headers {
		if v := headers.Get(k); utf8.ValidString(v) { // protobuf strings must be UTF-8
			flat[k] = v
		}
	}
	res, err := c.client.VerifyCallback(ctx, &pbProvider.VerifyCallbackRequest{ProviderId: provider, Body: body, Headers: flat, Query: rawQuery})
	if err != nil {
		return domain.VerifiedCallback{}, fmt.Errorf("%w: %v", domain.ErrCallbackUnavailable, err)
	}
	out := domain.VerifiedCallback{AckAccepted: res.AckAccepted, AckRejected: res.AckRejected}
	switch res.Outcome {
	case pbProvider.VerifyCallbackResponse_VERIFIED:
		out.ProviderID, out.Reference, out.Status = res.ProviderId, res.Reference, res.Status
		out.ExternalRef, out.PaidAmount, out.Currency = res.ExternalRef, res.PaidAmount, res.Currency
		return out, nil
	case pbProvider.VerifyCallbackResponse_INVALID_SIGNATURE:
		return out, domain.ErrCallbackSignature
	case pbProvider.VerifyCallbackResponse_MALFORMED:
		return out, domain.ErrCallbackMalformed
	case pbProvider.VerifyCallbackResponse_UNKNOWN_PROVIDER:
		return out, domain.ErrCallbackProvider
	default:
		return out, domain.ErrCallbackUnavailable
	}
}

func toResult(r *pbProvider.ProviderResult) domain.ProviderResult {
	if r == nil {
		return domain.ProviderResult{Status: "UNKNOWN"}
	}
	return domain.ProviderResult{Status: r.Status, ExternalRef: r.ExternalRef, Fee: r.Fee, RedirectURL: r.RedirectUrl}
}

func (c *ProviderClientImpl) InitiatePayment(ctx context.Context, paymentID uuid.UUID, providerID uuid.UUID, amount int64, currency string, environment string, payer domain.Payer, scheme string) (domain.ProviderResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.InitiatePayment(ctx, &pbProvider.InitiatePaymentRequest{
		PaymentId:    paymentID.String(),
		ProviderId:   providerID.String(),
		Amount:       amount,
		Currency:     currency,
		Environment:  environment,
		PayerMsisdn:  payer.Msisdn,
		PayerCountry: payer.Country,
		Scheme:       scheme,
	})
	if err != nil {
		return domain.ProviderResult{Status: "UNKNOWN"}, err
	}
	return domain.ProviderResult{Status: res.Status, ExternalRef: res.ExternalRef, Fee: res.Fee, RedirectURL: res.RedirectUrl, TryAnotherRail: res.TryAnotherRail}, nil
}

func (c *ProviderClientImpl) InitiateRefund(ctx context.Context, refundID uuid.UUID, providerID uuid.UUID, amount int64, currency string, originalExternalRef string, environment string) (domain.ProviderResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.InitiateRefund(ctx, &pbProvider.InitiateRefundRequest{
		RefundId:            refundID.String(),
		ProviderId:          providerID.String(),
		Amount:              amount,
		Currency:            currency,
		Environment:         environment,
		OriginalExternalRef: originalExternalRef,
	})
	if err != nil {
		return domain.ProviderResult{Status: "UNKNOWN"}, err
	}
	return domain.ProviderResult{Status: res.Status, ExternalRef: res.ExternalRef, Fee: res.Fee}, nil
}

func (c *ProviderClientImpl) QueryPaymentStatus(ctx context.Context, paymentID uuid.UUID, providerID uuid.UUID, externalRef string, environment string) (domain.ProviderResult, error) {
	return c.queryStatus(ctx, "COLLECT", paymentID, providerID, externalRef, environment)
}

func (c *ProviderClientImpl) QueryRefundStatus(ctx context.Context, refundID uuid.UUID, providerID uuid.UUID, externalRef string, environment string) (domain.ProviderResult, error) {
	return c.queryStatus(ctx, "REFUND", refundID, providerID, externalRef, environment)
}

func (c *ProviderClientImpl) queryStatus(ctx context.Context, operation string, reference uuid.UUID, providerID uuid.UUID, externalRef string, environment string) (domain.ProviderResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := c.client.QueryStatus(ctx, &pbProvider.QueryStatusRequest{
		ProviderId:  providerID.String(),
		Operation:   operation,
		Reference:   reference.String(),
		ExternalRef: externalRef,
		Environment: environment,
	})
	if err != nil {
		return domain.ProviderResult{Status: "UNKNOWN"}, err
	}
	return toResult(res.Result), nil
}

// --- Ledger Client ---
type LedgerClientImpl struct {
	client pbLedger.LedgerServiceClient
}

func NewLedgerClient(target string) (domain.LedgerClient, error) {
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

// merchantPayableAccount resolves the merchant's own payable account. There is no
// fallback: crediting a shared placeholder account would misattribute the money.
func (c *LedgerClientImpl) merchantPayableAccount(ctx context.Context, merchantID uuid.UUID, currency, environment string) (string, error) {
	if merchantID == uuid.Nil {
		return "", fmt.Errorf("ledger: merchant ID required")
	}
	res, err := c.client.GetOrCreateMerchantAccount(ctx, &pbLedger.GetOrCreateMerchantAccountRequest{
		MerchantId:   merchantID.String(),
		Currency:     currency,
		Environment:  environment,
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

func (c *LedgerClientImpl) RecordJournalEntry(ctx context.Context, p domain.DomesticPosting) (string, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	merchantAccountID, err := c.merchantPayableAccount(ctxWithTimeout, p.MerchantID, p.Currency, p.Environment)
	if err != nil {
		return "TIMEOUT", err // never post to a placeholder account; the caller retries
	}

	req := &pbLedger.RecordJournalEntryRequest{
		ReferenceType: "PAYMENT", ReferenceId: p.PaymentID.String(),
		ProviderId: p.ProviderID, ProviderTransactionId: p.ProviderTxID,
		Currency: p.Currency, Environment: p.Environment,
	}
	for _, l := range []*pbLedger.JournalLineRequest{
		{AccountGroup: "PROVIDER_RECEIVABLE", Amount: p.Amount, Direction: "DEBIT"}, // system account in this currency
		{AccountId: merchantAccountID, Amount: p.Amount - p.PlatformFee, Direction: "CREDIT"},
		{AccountGroup: groupRevenue, Amount: p.PlatformFee - p.TaxAmount, Direction: "CREDIT"},
		{AccountGroup: "TAX_PAYABLE", Holder: p.TaxCountry, Amount: p.TaxAmount, Direction: "CREDIT"},
	} {
		if l.Amount != 0 { // no fee or no tax
			req.Lines = append(req.Lines, l)
		}
	}

	res, err := c.client.RecordJournalEntry(ctxWithTimeout, req)
	if err != nil {
		return "TIMEOUT", err
	}
	if !res.Success {
		return "TIMEOUT", fmt.Errorf("ledger error: %s", res.Error)
	}
	return "COMMITTED", nil
}

func (c *LedgerClientImpl) RecordRefundJournalEntry(ctx context.Context, merchantID uuid.UUID, refundID uuid.UUID, paymentID uuid.UUID, amount int64, currency string, environment string) (string, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	merchantAccountID, err := c.merchantPayableAccount(ctxWithTimeout, merchantID, currency, environment)
	if err != nil {
		return "TIMEOUT", err // never post to a placeholder account; the caller retries
	}

	req := &pbLedger.RecordJournalEntryRequest{
		ReferenceType: "REFUND",
		ReferenceId:   refundID.String(),
		Currency:      currency,
		Environment:   environment,
		// A refund gives money back to the payer: it reduces the merchant's
		// balance and what the provider owes the platform (the reverse of a payment).
		Lines: []*pbLedger.JournalLineRequest{
			{
				AccountId: merchantAccountID,
				Amount:    amount,
				Direction: "DEBIT",
			},
			{
				AccountGroup: "PROVIDER_RECEIVABLE",
				Amount:       amount,
				Direction:    "CREDIT",
			},
		},
	}

	res, err := c.client.RecordJournalEntry(ctxWithTimeout, req)
	if err != nil {
		return "TIMEOUT", err
	}
	if !res.Success {
		return "TIMEOUT", fmt.Errorf("ledger error: %s", res.Error)
	}
	return "COMMITTED", nil
}

func (c *LedgerClientImpl) RecordCrossBorderEntry(ctx context.Context, p domain.CrossBorderPosting) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := c.client.RecordCrossBorderEntry(ctx, &pbLedger.RecordCrossBorderEntryRequest{
		PaymentId: p.PaymentID.String(), MerchantId: p.MerchantID.String(), Environment: p.Environment,
		ProviderId: p.ProviderID, ProviderTransactionId: p.ProviderTxID,
		SourceCurrency: p.SourceCurrency, SourceAmount: p.SourceAmount, PlatformFee: p.PlatformFee,
		TaxAmount: p.TaxAmount, TaxCountry: p.TaxCountry,
		TargetCurrency: p.TargetCurrency, TargetAmount: p.TargetAmount, FxLockId: p.FxLockID,
	})
	if err != nil {
		return 0, err
	}
	if !res.Success {
		return 0, fmt.Errorf("ledger error: %s", res.Error)
	}
	return res.MerchantCredit, nil
}

// Account groups and reference types of a cross-border refund's entries. The
// merchant's currency and the payer's meet in FX_POSITION, as for the payment.
const (
	groupFX       = "FX_POSITION"
	groupRevenue  = "PLATFORM_REVENUE"
	groupPayer    = "PAYER_RETURN_PAYABLE"
	groupProvider = "PROVIDER_RECEIVABLE"
)

// move posts amount from the debited to the credited account, once per reference.
func (c *LedgerClientImpl) move(ctx context.Context, refType string, r *domain.Refund, currency string, amount int64, debit, credit *pbLedger.JournalLineRequest) error {
	debit.Direction, debit.Amount, credit.Direction, credit.Amount = "DEBIT", amount, "CREDIT", amount
	res, err := c.client.RecordJournalEntry(ctx, &pbLedger.RecordJournalEntryRequest{
		ReferenceType: refType, ReferenceId: r.ID.String(), Currency: currency, Environment: r.Environment,
		Lines: []*pbLedger.JournalLineRequest{debit, credit},
	})
	switch {
	case err != nil:
		return err
	case res.InsufficientFunds:
		return domain.ErrInsufficientBalance
	case !res.Success:
		return fmt.Errorf("ledger error: %s", res.Error)
	}
	return nil
}

func group(g string) *pbLedger.JournalLineRequest {
	return &pbLedger.JournalLineRequest{AccountGroup: g}
}

func (c *LedgerClientImpl) HoldRefund(ctx context.Context, r *domain.Refund) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	merchant, err := c.merchantPayableAccount(ctx, r.MerchantID, r.MerchantCurrency, r.Environment)
	if err != nil {
		return err
	}
	from := &pbLedger.JournalLineRequest{AccountId: merchant, NoOverdraft: true}
	if err := c.move(ctx, "REFUND_FX", r, r.MerchantCurrency, r.MerchantAmount, from, group(groupFX)); err != nil {
		return err
	}
	return c.move(ctx, "REFUND_OWED", r, r.Currency, r.Amount, group(groupFX), group(groupPayer))
}

func (c *LedgerClientImpl) PayRefund(ctx context.Context, r *domain.Refund) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return c.move(ctx, "REFUND_PAID", r, r.Currency, r.Amount, group(groupPayer), group(groupProvider))
}

func (c *LedgerClientImpl) CancelRefund(ctx context.Context, r *domain.Refund) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	merchant, err := c.merchantPayableAccount(ctx, r.MerchantID, r.MerchantCurrency, r.Environment)
	if err != nil {
		return err
	}
	if err := c.move(ctx, "REFUND_CANCEL", r, r.Currency, r.Amount, group(groupPayer), group(groupFX)); err != nil {
		return err
	}
	return c.move(ctx, "REFUND_CANCEL_FX", r, r.MerchantCurrency, r.MerchantAmount, group(groupFX), &pbLedger.JournalLineRequest{AccountId: merchant})
}

// ShareRevenue: DR PLATFORM_REVENUE / CR REVENUE_SHARE_PAYABLE of each partner.
func (c *LedgerClientImpl) ShareRevenue(ctx context.Context, p *domain.Payment, parts []domain.PartnerShare) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req := &pbLedger.RecordJournalEntryRequest{
		ReferenceType: "REVENUE_SHARE", ReferenceId: p.ID.String(), Currency: p.Currency, Environment: p.Environment,
	}
	var total int64
	for _, part := range parts {
		total += part.Amount
		req.Lines = append(req.Lines, &pbLedger.JournalLineRequest{AccountGroup: "REVENUE_SHARE_PAYABLE", Holder: part.Party, Amount: part.Amount, Direction: "CREDIT"})
	}
	req.Lines = append(req.Lines, &pbLedger.JournalLineRequest{AccountGroup: groupRevenue, Amount: total, Direction: "DEBIT"})
	res, err := c.client.RecordJournalEntry(ctx, req)
	if err == nil && !res.Success {
		err = fmt.Errorf("ledger error: %s", res.Error)
	}
	return err
}

func (c *LedgerClientImpl) RecordReturnOwed(ctx context.Context, paymentID uuid.UUID) error {
	return c.recordReturn(ctx, paymentID, pbLedger.RecordReturnRequest_OWED)
}

func (c *LedgerClientImpl) RecordReturnPaid(ctx context.Context, paymentID uuid.UUID) error {
	return c.recordReturn(ctx, paymentID, pbLedger.RecordReturnRequest_PAID)
}

func (c *LedgerClientImpl) recordReturn(ctx context.Context, paymentID uuid.UUID, step pbLedger.RecordReturnRequest_Step) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := c.client.RecordReturn(ctx, &pbLedger.RecordReturnRequest{PaymentId: paymentID.String(), Step: step})
	return err
}

// asMerchant limits a ledger read to the merchant whose API key was verified
// and to that key's environment; ledger-service refuses reads without it.
func asMerchant(ctx context.Context, merchantID uuid.UUID, environment string) (context.Context, error) {
	return grpcauth.WithOutgoingRequestContext(ctx, &authpb.RequestContext{
		MerchantId: merchantID.String(), AuthType: "USER", Environment: environment,
	})
}

func (c *LedgerClientImpl) GetBalances(ctx context.Context, merchantID uuid.UUID, environment string, currency string) ([]domain.AccountBalance, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ctxWithTimeout, err := asMerchant(ctxWithTimeout, merchantID, environment)
	if err != nil {
		return nil, err
	}

	res, err := c.client.GetLedgerBalances(ctxWithTimeout, &pbLedger.GetLedgerBalancesRequest{
		MerchantId: merchantID.String(),
		Currency:   currency,
	})
	if err != nil {
		return nil, err
	}

	var balances []domain.AccountBalance
	for _, b := range res.Balances {
		balances = append(balances, domain.AccountBalance{
			AccountID:         b.AccountId,
			AccountType:       b.AccountType,
			AccountGroup:      b.AccountGroup,
			Currency:          b.Currency,
			BalanceMinorUnits: b.BalanceMinorUnits,
		})
	}
	return balances, nil
}

func (c *LedgerClientImpl) GetTransactions(ctx context.Context, merchantID uuid.UUID, environment string, currency string, limit int, afterCursor string) ([]domain.LedgerTransaction, string, bool, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ctxWithTimeout, err := asMerchant(ctxWithTimeout, merchantID, environment)
	if err != nil {
		return nil, "", false, err
	}

	res, err := c.client.GetLedgerEntriesPaginated(ctxWithTimeout, &pbLedger.GetLedgerEntriesPaginatedRequest{
		MerchantId:  merchantID.String(),
		Currency:    currency,
		Limit:       int32(limit),
		AfterCursor: afterCursor,
	})
	if err != nil {
		return nil, "", false, err
	}

	var txns []domain.LedgerTransaction
	for _, e := range res.Entries {
		txns = append(txns, domain.LedgerTransaction{
			ID:                    e.JournalEntryId,
			ReferenceType:         e.ReferenceType,
			ReferenceID:           e.ReferenceId,
			ProviderID:            e.ProviderId,
			ProviderTransactionID: e.ProviderTransactionId,
			Amount:                e.Amount,
			Currency:              e.Currency,
			EffectiveAt:           e.EffectiveAt,
		})
	}
	return txns, res.NextCursor, res.HasMore, nil
}
