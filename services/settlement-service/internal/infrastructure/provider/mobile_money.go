package provider

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	grpcauth "payment-gateway/go-grpc-auth"
	pbProvider "payment-gateway/provider-service/proto"
	"payment-gateway/settlement-service/internal/domain"
)

// MobileMoneyPayoutProvider pays merchants out through provider-service, using
// the rail chosen for the merchant's payout destination (e.g. M-Pesa B2C).
type MobileMoneyPayoutProvider struct {
	client pbProvider.ProviderServiceClient
}

func NewMobileMoneyPayoutProvider(target string) (domain.PayoutProvider, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return NewMobileMoneyPayoutProviderWith(pbProvider.NewProviderServiceClient(conn)), nil
}

func NewMobileMoneyPayoutProviderWith(c pbProvider.ProviderServiceClient) domain.PayoutProvider {
	return &MobileMoneyPayoutProvider{client: c}
}

// providerID is provider-service's canonical ID for a provider code. No code
// stays empty: provider-service takes that in TEST only.
func providerID(code string) string {
	if code == "" {
		return ""
	}
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte("provider."+strings.ToLower(code))).String()
}

func toResult(r *pbProvider.ProviderResult) domain.PayoutResult {
	if r == nil {
		return domain.PayoutResult{Status: domain.ProviderStatusUnknown}
	}
	status := domain.PayoutResultStatus(strings.ToUpper(r.Status))
	switch status {
	case domain.ProviderStatusSuccess, domain.ProviderStatusPending, domain.ProviderStatusFailed, domain.ProviderStatusNotFound:
	default:
		status = domain.ProviderStatusUnknown
	}
	return domain.PayoutResult{Status: status, ProviderReference: r.ExternalRef, Fee: r.Fee, TryAnotherRail: r.TryAnotherRail}
}

func (p *MobileMoneyPayoutProvider) InitiatePayout(ctx context.Context, req domain.PayoutRequest) (domain.PayoutResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out := &pbProvider.PayoutRequest{
		PayoutId: req.ReferenceID, ProviderId: providerID(req.Rail), Scheme: req.Scheme, Amount: req.Amount,
		Currency: req.Currency, Environment: req.Environment, PayeeCountry: req.Country, PayeeName: req.AccountName,
	}
	if req.Method == domain.MethodBank {
		out.PayeeAccount, out.PayeeBank = req.Account, req.BankCode
	} else {
		out.PayeeMsisdn = req.Account
	}
	res, err := p.client.Payout(ctx, out)
	if err != nil {
		// Transport error: the payout may have been sent.
		return domain.PayoutResult{Status: domain.ProviderStatusUnknown}, fmt.Errorf("provider-service Payout: %w", err)
	}
	return toResult(res.GetResult()), nil
}

func (p *MobileMoneyPayoutProvider) GetPayoutStatus(ctx context.Context, q domain.PayoutQuery) (domain.PayoutResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, err := p.client.QueryStatus(ctx, &pbProvider.QueryStatusRequest{
		ProviderId: providerID(q.Rail), Operation: "PAYOUT", Reference: q.ReferenceID,
		ExternalRef: q.ExternalRef, Environment: q.Environment,
	})
	if err != nil {
		return domain.PayoutResult{Status: domain.ProviderStatusUnknown}, fmt.Errorf("provider-service QueryStatus: %w", err)
	}
	return toResult(res.GetResult()), nil
}
