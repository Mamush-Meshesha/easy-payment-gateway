package grpc

import (
	"context"
	"testing"

	"payment-gateway/go-callbackauth"
	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
	"payment-gateway/provider-service/internal/service"
	pb "payment-gateway/provider-service/proto"
)

type catalogRepo struct{ domain.ProviderRepository }

func (catalogRepo) GetProviderByCode(_ context.Context, code string) (*domain.Provider, error) {
	if code != "mpesa" && code != "cbebirr" {
		return nil, domain.ErrProviderNotFound
	}
	return &domain.Provider{ID: domain.ProviderIDForCode(code), Code: code, Status: domain.ProviderStatusActive}, nil
}

func TestVerifyCallback_Outcomes(t *testing.T) {
	s := NewProviderGrpcServer(service.NewProviderService(catalogRepo{}, integration.NewRegistry(map[string]domain.ProviderAdapter{
		"mpesa": integration.NewMPesaAdapter(integration.MPesaConfig{CallbackTokenSecret: "k"}),
	})))
	token, _ := callbackauth.Token("k", "p1")
	paid := `{"Body":{"stkCallback":{"ResultCode":0,"CallbackMetadata":{"Item":[{"Name":"Amount","Value":100.00},{"Name":"MpesaReceiptNumber","Value":"SAF1"}]}}}}`

	for name, c := range map[string]struct {
		provider, query, body string
		want                  pb.VerifyCallbackResponse_Outcome
	}{
		"verified":    {"mpesa", "payment_id=p1&token=" + token, paid, pb.VerifyCallbackResponse_VERIFIED},
		"forged":      {"mpesa", "payment_id=p2&token=" + token, paid, pb.VerifyCallbackResponse_INVALID_SIGNATURE},
		"bad query":   {"mpesa", "%zz", paid, pb.VerifyCallbackResponse_INVALID_SIGNATURE},
		"malformed":   {"mpesa", "payment_id=p1&token=" + token, "x", pb.VerifyCallbackResponse_MALFORMED},
		"not enabled": {"cbebirr", "", "{}", pb.VerifyCallbackResponse_UNAVAILABLE},
		"unknown":     {"nobody", "", "{}", pb.VerifyCallbackResponse_UNKNOWN_PROVIDER},
	} {
		r, err := s.VerifyCallback(context.Background(), &pb.VerifyCallbackRequest{ProviderId: c.provider, Query: c.query, Body: []byte(c.body)})
		if err != nil || r.Outcome != c.want {
			t.Errorf("%s: %v err=%v, want %v", name, r, err, c.want)
			continue
		}
		if c.want != pb.VerifyCallbackResponse_VERIFIED {
			if r.Reference+r.Status+r.PaidAmount != "" {
				t.Errorf("%s: a refused callback must carry no event: %v", name, r)
			}
			continue
		}
		if r.Reference != "p1" || r.Status != "SUCCESS" || r.ExternalRef != "SAF1" || r.PaidAmount != "100.00" ||
			r.ProviderId != domain.ProviderIDForCode("mpesa").String() || r.AckAccepted != `{"ResultCode":0,"ResultDesc":"Accepted"}` {
			t.Errorf("verified: %v", r)
		}
	}
}
