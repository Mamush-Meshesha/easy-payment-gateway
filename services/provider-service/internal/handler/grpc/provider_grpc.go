package grpc

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"payment-gateway/go-callbackauth"
	"payment-gateway/provider-service/internal/conformance"
	"payment-gateway/provider-service/internal/domain"
	pb "payment-gateway/provider-service/proto"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ProviderGrpcServer struct {
	pb.UnimplementedProviderServiceServer
	service domain.ProviderService
}

func NewProviderGrpcServer(service domain.ProviderService) *ProviderGrpcServer {
	return &ProviderGrpcServer{service: service}
}

func (s *ProviderGrpcServer) GetProviderStatus(ctx context.Context, req *pb.ProviderStatusRequest) (*pb.ProviderStatusResponse, error) {
	provider, err := s.service.GetProvider(ctx, req.ProviderId)
	if err != nil {
		if err == domain.ErrProviderNotFound {
			return &pb.ProviderStatusResponse{
				IsActive: false,
				Error:    "Provider not found",
			}, nil
		}
		return &pb.ProviderStatusResponse{
			IsActive: false,
			Error:    err.Error(),
		}, nil
	}

	return &pb.ProviderStatusResponse{
		IsActive: provider.Status == domain.ProviderStatusActive,
		Error:    "",
	}, nil
}

// reply turns an adapter outcome into a response. A definitive FAILED is a
// normal answer (so the caller fails the operation cleanly); any other error is
// a transport error, which callers treat as UNKNOWN.
func reply(op, ref string, r domain.Result, err error) (*pb.ProviderResult, error) {
	if err != nil && r.Status != domain.StatusFailed {
		return nil, err
	}
	if err != nil {
		log.Printf("[PROVIDER] %s %s rejected: %v", op, ref, err)
	}
	return &pb.ProviderResult{Status: r.Status, ExternalRef: r.ExternalRef, Fee: r.Fee, RedirectUrl: r.RedirectURL, TryAnotherRail: r.TryAnotherRail}, nil
}

func (s *ProviderGrpcServer) InitiatePayment(ctx context.Context, req *pb.InitiatePaymentRequest) (*pb.InitiatePaymentResponse, error) {
	res, err := s.service.Collect(ctx, req.ProviderId, domain.CollectRequest{
		Ref: req.PaymentId, Amount: req.Amount, Currency: req.Currency, Environment: req.Environment,
		Payer: domain.Payer{Msisdn: req.PayerMsisdn, Country: req.PayerCountry}, Scheme: req.Scheme,
	})
	r, err := reply("payment", req.PaymentId, res, err)
	if err != nil {
		return nil, err
	}
	return &pb.InitiatePaymentResponse{Status: r.Status, ExternalRef: r.ExternalRef, Fee: r.Fee, RedirectUrl: r.RedirectUrl, TryAnotherRail: r.TryAnotherRail}, nil
}

func (s *ProviderGrpcServer) InitiateRefund(ctx context.Context, req *pb.InitiateRefundRequest) (*pb.InitiateRefundResponse, error) {
	res, err := s.service.Refund(ctx, req.ProviderId, domain.RefundRequest{
		Ref: req.RefundId, OriginalExternalRef: req.OriginalExternalRef,
		Amount: req.Amount, Currency: req.Currency, Environment: req.Environment,
	})
	r, err := reply("refund", req.RefundId, res, err)
	if err != nil {
		return nil, err
	}
	return &pb.InitiateRefundResponse{Status: r.Status, ExternalRef: r.ExternalRef, Fee: r.Fee}, nil
}

func (s *ProviderGrpcServer) Payout(ctx context.Context, req *pb.PayoutRequest) (*pb.PayoutResponse, error) {
	res, err := s.service.Payout(ctx, req.ProviderId, domain.PayoutRequest{
		Ref: req.PayoutId, Amount: req.Amount, Currency: req.Currency, Environment: req.Environment,
		Payee: domain.Party{Msisdn: req.PayeeMsisdn, Country: req.PayeeCountry}, PayeeName: req.PayeeName,
		Scheme: req.Scheme, Account: req.PayeeAccount, BankCode: req.PayeeBank,
	})
	r, err := reply("payout", req.PayoutId, res, err)
	if err != nil {
		return nil, err
	}
	return &pb.PayoutResponse{Result: r}, nil
}

func (s *ProviderGrpcServer) QueryStatus(ctx context.Context, req *pb.QueryStatusRequest) (*pb.QueryStatusResponse, error) {
	res, err := s.service.QueryStatus(ctx, req.ProviderId, domain.QueryRequest{
		Operation: req.Operation, Ref: req.Reference, ExternalRef: req.ExternalRef, Environment: req.Environment,
	})
	if err != nil && res.Status != domain.StatusFailed {
		// The provider could not answer: report UNKNOWN as data so the caller
		// keeps the operation pending and tries again later.
		log.Printf("[PROVIDER] status query %s %s: %v", req.Operation, req.Reference, err)
		return &pb.QueryStatusResponse{Result: &pb.ProviderResult{Status: domain.StatusUnknown, ExternalRef: req.ExternalRef}}, nil
	}
	r, _ := reply("query", req.Reference, res, err)
	return &pb.QueryStatusResponse{Result: r}, nil
}

func (s *ProviderGrpcServer) GetBalance(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GetBalanceResponse, error) {
	list, err := s.service.Balance(ctx, req.ProviderId, req.Environment)
	if errors.Is(err, domain.ErrNotSupported) {
		return nil, status.Error(codes.Unimplemented, "this partner does not report its balance")
	}
	if err != nil {
		log.Printf("[PROVIDER] balance of %s: %v", req.ProviderId, err)
		return nil, status.Error(codes.Unavailable, "the partner's balance is not available")
	}
	out := &pb.GetBalanceResponse{}
	for _, b := range list {
		out.Balances = append(out.Balances, &pb.CurrencyBalance{Currency: b.Currency, Amount: b.Amount})
	}
	return out, nil
}

func (s *ProviderGrpcServer) GetStatement(ctx context.Context, req *pb.GetStatementRequest) (*pb.GetStatementResponse, error) {
	from, err1 := time.Parse(time.RFC3339Nano, req.From)
	to, err2 := time.Parse(time.RFC3339Nano, req.To)
	if err1 != nil || err2 != nil || !from.Before(to) || req.ProviderId == "" {
		return nil, status.Error(codes.InvalidArgument, "the provider and a period are required")
	}
	st, err := s.service.Statement(ctx, req.ProviderId, req.Environment, strings.ToUpper(req.Currency), from, to)
	switch {
	case errors.Is(err, domain.ErrNotSupported), errors.Is(err, domain.ErrProviderNotFound):
		return nil, status.Error(codes.Unimplemented, "this partner's API has no statement of this account")
	case err != nil:
		log.Printf("[PROVIDER] statement of %s: %v", req.ProviderId, err)
		return nil, status.Error(codes.Unavailable, "the partner's statement is not available")
	}
	out := &pb.GetStatementResponse{OpeningBalance: st.Opening, ClosingBalance: st.Closing}
	for _, l := range st.Lines {
		out.Lines = append(out.Lines, &pb.StatementLine{References: l.References, Out: l.Out, Amount: l.Amount, Fee: l.Fee, At: l.At.UTC().Format(time.RFC3339Nano), Text: l.Text})
	}
	return out, nil
}

// VerifyCallback answers a refused callback as data, so that the caller can tell
// it from a failed call to this service.
func (s *ProviderGrpcServer) VerifyCallback(ctx context.Context, req *pb.VerifyCallbackRequest) (*pb.VerifyCallbackResponse, error) {
	headers := http.Header{}
	for k, v := range req.Headers {
		headers.Set(k, v)
	}
	query, err := url.ParseQuery(req.Query)
	if err != nil {
		query = url.Values{} // a token in it is then missing: refused
	}
	ev, ack, err := s.service.VerifyCallback(ctx, req.ProviderId, domain.CallbackRequest{Body: req.Body, Headers: headers, Query: query})
	out := &pb.VerifyCallbackResponse{AckAccepted: jsonText(ack.Accepted), AckRejected: jsonText(ack.Rejected)}
	switch {
	case err == nil:
		out.Outcome = pb.VerifyCallbackResponse_VERIFIED
		out.ProviderId, out.Reference, out.Status = ev.ProviderID, ev.Ref, ev.Status
		out.ExternalRef, out.PaidAmount, out.Currency = ev.ExternalRef, ev.PaidAmount, ev.Currency
		return out, nil
	case errors.Is(err, callbackauth.ErrMissingSignature), errors.Is(err, callbackauth.ErrInvalidSignature):
		out.Outcome = pb.VerifyCallbackResponse_INVALID_SIGNATURE
	case errors.Is(err, domain.ErrMalformedCallback):
		out.Outcome = pb.VerifyCallbackResponse_MALFORMED
	case errors.Is(err, domain.ErrProviderNotFound), errors.Is(err, domain.ErrNotSupported):
		out.Outcome = pb.VerifyCallbackResponse_UNKNOWN_PROVIDER
	case errors.Is(err, callbackauth.ErrNotConfigured), errors.Is(err, domain.ErrProviderNotEnabled):
		out.Outcome = pb.VerifyCallbackResponse_UNAVAILABLE
	default:
		return nil, status.Error(codes.Internal, "could not verify the callback")
	}
	log.Printf("[PROVIDER] callback for %q refused: %v", req.ProviderId, err)
	return out, nil
}

func jsonText(v any) string {
	if v == nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// RunConformance is for admin-service, which stores the outcome on the scheme.
func (s *ProviderGrpcServer) RunConformance(ctx context.Context, req *pb.RunConformanceRequest) (*pb.RunConformanceResponse, error) {
	rep, err := conformance.Run(ctx, req.ProviderId, req.Scheme, req.Currency)
	if errors.Is(err, conformance.ErrNoCases) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if err != nil {
		log.Printf("[CONFORMANCE] %s for %s %s: %v", req.ProviderId, req.Scheme, req.Currency, err)
		return nil, status.Error(codes.Internal, "the conformance kit could not run")
	}
	out := &pb.RunConformanceResponse{CertifiedCapabilities: rep.Certified}
	for _, r := range rep.Results {
		out.Checks = append(out.Checks, &pb.ConformanceCheck{
			Name: r.Check, Capability: r.Capability, Outcome: string(r.Outcome), Recorded: r.Recorded, Detail: r.Detail,
		})
	}
	return out, nil
}

// ListProviders is the catalog for the admin console (admin-service only, see the gRPC policy).
func (s *ProviderGrpcServer) ListProviders(ctx context.Context, _ *pb.ListProvidersRequest) (*pb.ListProvidersResponse, error) {
	providers, err := s.service.ListProviders(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "could not list providers")
	}
	out := make([]*pb.ProviderInfo, 0, len(providers))
	for i := range providers {
		out = append(out, s.info(&providers[i]))
	}
	return &pb.ListProvidersResponse{Providers: out}, nil
}

// SetProviderStatus pauses or resumes a provider (admin-service only). actor_id is
// the admin user id admin-service authenticated; the policy limits the caller.
func (s *ProviderGrpcServer) SetProviderStatus(ctx context.Context, req *pb.SetProviderStatusRequest) (*pb.ProviderInfo, error) {
	p, err := s.service.SetStatus(ctx, req.ProviderId, domain.ProviderStatus(req.Status), req.Reason, req.ActorId)
	switch {
	case err == nil:
		log.Printf("[PROVIDER] %s set to %s by %s: %s", p.Code, p.Status, req.ActorId, p.StatusReason)
		return s.info(p), nil
	case errors.Is(err, domain.ErrInvalidInput):
		return nil, status.Error(codes.InvalidArgument, "status must be ACTIVE or INACTIVE, with a reason of 5 to 500 characters")
	case errors.Is(err, domain.ErrProviderNotFound):
		return nil, status.Error(codes.NotFound, "provider not found")
	case errors.Is(err, domain.ErrStatusConflict):
		return nil, status.Error(codes.FailedPrecondition, "the provider already has that status or changed meanwhile")
	default:
		return nil, status.Error(codes.Internal, "could not change the provider status")
	}
}

func (s *ProviderGrpcServer) info(p *domain.Provider) *pb.ProviderInfo {
	live, sandbox := s.service.Serving(p.Code)
	currencies := make([]string, 0, len(p.Capabilities))
	refund := false
	for _, c := range p.Capabilities {
		if c.Operation == "PAYMENT" && !slices.Contains(currencies, c.Currency) {
			currencies = append(currencies, c.Currency)
		}
		refund = refund || c.SupportsRefund
	}
	slices.Sort(currencies)
	caps := s.service.Capabilities(p.Code)
	var changedAt int64
	if p.StatusChangedAt != nil {
		changedAt = p.StatusChangedAt.UnixMilli()
	}
	return &pb.ProviderInfo{
		Id: p.ID.String(), Code: p.Code, Name: p.Name, Country: p.Country, Status: string(p.Status),
		Currencies: currencies, SupportsRefund: refund, LiveEnabled: live, Sandbox: sandbox,
		StatusReason: p.StatusReason, StatusChangedAt: changedAt, StatusChangedBy: p.StatusChangedBy,
		Operations: caps.Operations, Schemes: caps.Schemes, Async: caps.Async, RefundWindowDays: int32(caps.RefundWindowDays),
	}
}
