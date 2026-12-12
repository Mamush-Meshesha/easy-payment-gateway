package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	pbProvider "payment-gateway/provider-service/proto"
	"payment-gateway/settlement-service/internal/domain"
)

type fakeProviderClient struct {
	pbProvider.ProviderServiceClient
	payout *pbProvider.PayoutRequest
	query  *pbProvider.QueryStatusRequest
	status string
	err    error
}

func (f *fakeProviderClient) Payout(ctx context.Context, in *pbProvider.PayoutRequest, _ ...grpc.CallOption) (*pbProvider.PayoutResponse, error) {
	f.payout = in
	if f.err != nil {
		return nil, f.err
	}
	return &pbProvider.PayoutResponse{Result: &pbProvider.ProviderResult{Status: f.status, ExternalRef: "AG_1"}}, nil
}

func (f *fakeProviderClient) QueryStatus(ctx context.Context, in *pbProvider.QueryStatusRequest, _ ...grpc.CallOption) (*pbProvider.QueryStatusResponse, error) {
	f.query = in
	if f.err != nil {
		return nil, f.err
	}
	return &pbProvider.QueryStatusResponse{Result: &pbProvider.ProviderResult{Status: f.status, ExternalRef: "RCPT"}}, nil
}

func TestMobileMoneyPayoutProvider(t *testing.T) {
	f := &fakeProviderClient{status: "PENDING"}
	p := NewMobileMoneyPayoutProviderWith(f)
	ctx := context.Background()

	r, err := p.InitiatePayout(ctx, domain.PayoutRequest{ReferenceID: "po-1", Amount: 500, Currency: "KES",
		Environment: "LIVE", Rail: "MPESA", Country: "KE", Account: "254711223344", AccountName: "Abebe Bikila"})
	wantID := uuid.NewSHA1(uuid.NameSpaceDNS, []byte("provider.mpesa")).String()
	if err != nil || r.Status != domain.ProviderStatusPending || r.ProviderReference != "AG_1" {
		t.Fatalf("got %+v err=%v", r, err)
	}
	if f.payout.ProviderId != wantID || f.payout.PayeeMsisdn != "254711223344" || f.payout.PayeeCountry != "KE" || f.payout.PayeeName != "Abebe Bikila" || f.payout.Environment != "LIVE" {
		t.Errorf("sent %+v", f.payout)
	}

	f.status = "weird"
	if r, _ := p.GetPayoutStatus(ctx, domain.PayoutQuery{ReferenceID: "po-1", Rail: "mpesa", ExternalRef: "AG_1"}); r.Status != domain.ProviderStatusUnknown {
		t.Errorf("unrecognised status must be UNKNOWN, got %s", r.Status)
	}
	if f.query.Operation != "PAYOUT" || f.query.ExternalRef != "AG_1" {
		t.Errorf("query %+v", f.query)
	}

	f.err = errors.New("unavailable")
	if r, err := p.InitiatePayout(ctx, domain.PayoutRequest{Rail: "mpesa"}); err == nil || r.Status != domain.ProviderStatusUnknown {
		t.Errorf("transport error must be UNKNOWN with an error, got %+v %v", r, err)
	}
}

// A bank destination goes out as a scheme with its account, without a provider.
func TestBankPayout(t *testing.T) {
	f := &fakeProviderClient{status: "PENDING"}
	p := NewMobileMoneyPayoutProviderWith(f)
	if _, err := p.InitiatePayout(context.Background(), domain.PayoutRequest{ReferenceID: "po-1", Amount: 500, Currency: "KES", Environment: "TEST",
		Method: domain.MethodBank, Scheme: "bank_ke", Country: "KE", Account: "0110123451", BankCode: "KCB", AccountName: "Duka Ltd"}); err != nil {
		t.Fatal(err)
	}
	s := f.payout
	if s.ProviderId != "" || s.Scheme != "bank_ke" || s.PayeeAccount != "0110123451" || s.PayeeBank != "KCB" || s.PayeeMsisdn != "" || s.PayeeName != "Duka Ltd" {
		t.Errorf("sent %+v", s)
	}
	if _, err := p.GetPayoutStatus(context.Background(), domain.PayoutQuery{ReferenceID: "po-1"}); err != nil || f.query.ProviderId != "" {
		t.Errorf("query %+v err=%v", f.query, err)
	}
}
