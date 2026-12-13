package grpcserver

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"log"
	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Page sizes for GetPayments; the server never returns more than maxPageSize.
const (
	defaultPageSize = 50
	maxPageSize     = 100
	// maxStatsRange bounds one stats query so the aggregate stays cheap.
	maxStatsRange = 366 * 24 * time.Hour
	// maxCorridorPayments bounds one KPI read; more means narrow the range.
	maxCorridorPayments = 10_000
	maxInvoices         = 120 // ten years of months
)

type PaymentReadGrpcServer struct {
	pb.UnimplementedPaymentReadServiceServer
	repo     domain.PaymentRepository
	invoices domain.InvoiceRepository
	quotes   domain.QuoteRepository
	payers   payerCountries
}

// payerCountries is the part of the orchestrator that knows where payers can pay from.
type payerCountries interface {
	PayerCountries(ctx context.Context, merchantID uuid.UUID, environment string) (string, []domain.PayerOption, error)
}

func NewPaymentReadGrpcServer(repo domain.PaymentRepository, invoices domain.InvoiceRepository, quotes domain.QuoteRepository, payers payerCountries) *PaymentReadGrpcServer {
	return &PaymentReadGrpcServer{repo: repo, invoices: invoices, quotes: quotes, payers: payers}
}

// merchantScope checks that the caller may read the merchant and says in which
// environment; without one, TEST and LIVE would mix.
func merchantScope(ctx context.Context, id string) (uuid.UUID, string, error) {
	if err := grpcauth.RequireMerchant(ctx, id); err != nil {
		return uuid.Nil, "", status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}
	merchantID, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, "", status.Error(codes.InvalidArgument, "invalid merchant id")
	}
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	if reqCtx == nil || (reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE") {
		return uuid.Nil, "", status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	return merchantID, reqCtx.Environment, nil
}

func (s *PaymentReadGrpcServer) ListQuotes(ctx context.Context, req *pb.ListQuotesRequest) (*pb.ListQuotesResponse, error) {
	merchantID, env, err := merchantScope(ctx, req.MerchantId)
	if err != nil {
		return nil, err
	}
	limit := int(req.Limit)
	if limit <= 0 || limit > maxPageSize {
		limit = defaultPageSize
	}
	list, total, err := s.quotes.ListQuotes(ctx, merchantID, env, limit, max(int(req.Offset), 0))
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list quotes")
	}
	res := &pb.ListQuotesResponse{Total: int32(total)}
	now := time.Now()
	for _, q := range list {
		sum := &pb.QuoteSummary{
			Id: q.ID.String(), Status: q.Status(now), PayerCountry: q.PayerCountry, PayerAmount: q.PayerAmount, PayerCurrency: q.PayerCurrency,
			MerchantAmount: q.MerchantAmount, MerchantCurrency: q.MerchantCurrency, FeeAmount: q.FeeAmount, FxRate: q.FxRate,
			PaymentMethod: q.PaymentMethod, CreatedAt: q.CreatedAt.UTC().Format(time.RFC3339), ExpiresAt: q.ExpiresAt.UTC().Format(time.RFC3339),
			Checkout: q.CheckoutSessionID != nil,
		}
		if q.PaymentID != nil {
			sum.PaymentId = q.PaymentID.String()
		}
		res.Quotes = append(res.Quotes, sum)
	}
	return res, nil
}

func (s *PaymentReadGrpcServer) ListPayerCountries(ctx context.Context, req *pb.ListPayerCountriesRequest) (*pb.ListPayerCountriesResponse, error) {
	merchantID, env, err := merchantScope(ctx, req.MerchantId)
	if err != nil {
		return nil, err
	}
	currency, options, err := s.payers.PayerCountries(ctx, merchantID, env)
	if err != nil {
		log.Printf("[PAYER COUNTRIES] merchant %s: %v", merchantID, err)
		return nil, status.Error(codes.Unavailable, "the countries cannot be read now")
	}
	res := &pb.ListPayerCountriesResponse{Currency: currency}
	for _, o := range options {
		c := &pb.PayerCountry{Country: o.Country, Name: o.Name, Currency: o.Currency, CrossBorder: o.Corridor != ""}
		for _, m := range o.Methods {
			c.Methods = append(c.Methods, cmp.Or(m.Name, m.Code))
		}
		res.Countries = append(res.Countries, c)
	}
	return res, nil
}

func (s *PaymentReadGrpcServer) GetPayment(ctx context.Context, req *pb.GetPaymentRequest) (*pb.GetPaymentResponse, error) {
	if err := grpcauth.RequireMerchant(ctx, req.MerchantId); err != nil {
		return nil, status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}

	paymentID, err := uuid.Parse(req.PaymentId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid payment id")
	}

	var merchantID uuid.UUID
	if req.MerchantId != "" {
		parsed, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid merchant id")
		}
		merchantID = parsed
	}

	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	env := ""
	if reqCtx != nil {
		env = reqCtx.Environment
	}

	payment, err := s.repo.GetPaymentByID(ctx, paymentID, env)
	if err != nil {
		if err == domain.ErrPaymentNotFound {
			return nil, status.Error(codes.NotFound, "payment not found")
		}
		return nil, status.Error(codes.Internal, "internal server error")
	}

	if payment.MerchantID != merchantID {
		return nil, status.Error(codes.PermissionDenied, "payment does not belong to merchant")
	}

	legs, err := s.repo.GetPaymentLegs(ctx, payment.ID)
	if err != nil {
		return nil, status.Error(codes.Internal, "internal server error")
	}
	superAdmin := reqCtx != nil && slices.Contains(reqCtx.Roles, "SUPER_ADMIN")
	pbLegs := make([]*pb.PaymentLegSummary, 0, len(legs))
	for _, l := range legs {
		leg := &pb.PaymentLegSummary{
			Leg: l.Leg, Status: l.Status, ProviderCode: l.ProviderCode,
			Amount: l.Amount, Currency: l.Currency, StartedAt: l.StartedAt.Format(time.RFC3339),
		}
		// What partners charge the platform is not for merchants; the FX spread,
		// which they pay, is.
		if superAdmin || l.Leg == domain.LegFX {
			leg.CostAmount, leg.CostCurrency = l.CostAmount, l.CostCurrency
		}
		if l.CompletedAt != nil {
			leg.CompletedAt = l.CompletedAt.Format(time.RFC3339)
		}
		if l.ExpectedAt != nil {
			leg.ExpectedAt = l.ExpectedAt.UTC().Format(time.RFC3339)
		}
		pbLegs = append(pbLegs, leg)
	}

	return &pb.GetPaymentResponse{Payment: toSummary(payment), Legs: pbLegs}, nil
}

func (s *PaymentReadGrpcServer) GetPayments(ctx context.Context, req *pb.GetPaymentsRequest) (*pb.GetPaymentsResponse, error) {
	if err := grpcauth.RequireMerchant(ctx, req.MerchantId); err != nil {
		return nil, status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}

	var merchantID uuid.UUID
	if req.MerchantId != "" {
		parsed, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid merchant id")
		}
		merchantID = parsed
	}

	limit := int(req.Limit)
	if limit <= 0 || limit > maxPageSize {
		limit = defaultPageSize
	}

	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	env := ""
	if reqCtx != nil {
		env = reqCtx.Environment
	}

	var err error
	q := domain.PaymentQuery{MerchantID: merchantID, Environment: env, Limit: limit + 1}
	if f := req.Filter; f != nil {
		q.Status = strings.ToUpper(strings.TrimSpace(f.Status))
		q.Currency = strings.ToUpper(strings.TrimSpace(f.Currency))
		q.PaymentMethod = strings.ToUpper(strings.TrimSpace(f.PaymentMethod))
		q.Reference = strings.TrimSpace(f.Reference)
		q.SettlementStatus = strings.ToUpper(strings.TrimSpace(f.SettlementStatus))
		if q.CreatedFrom, err = parseTime(f.FromCreatedAt); err != nil {
			return nil, status.Error(codes.InvalidArgument, "from_created_at must be RFC 3339")
		}
		if q.CreatedTo, err = parseTime(f.ToCreatedAt); err != nil {
			return nil, status.Error(codes.InvalidArgument, "to_created_at must be RFC 3339")
		}
	}
	if req.AfterCursor != "" {
		if q.After, err = decodeCursor(req.AfterCursor); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid cursor")
		}
	}

	// One extra row tells whether another page exists.
	payments, err := s.repo.ListPayments(ctx, q)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get payments")
	}
	hasMore := len(payments) > limit
	if hasMore {
		payments = payments[:limit]
	}

	summaries := make([]*pb.PaymentSummary, 0, len(payments))
	for _, p := range payments {
		summaries = append(summaries, toSummary(p))
	}

	nextCursor := ""
	if hasMore {
		last := payments[len(payments)-1]
		nextCursor = encodeCursor(domain.PaymentCursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}

	return &pb.GetPaymentsResponse{Payments: summaries, NextCursor: nextCursor, HasMore: hasMore}, nil
}

func (s *PaymentReadGrpcServer) GetPaymentStatusHistory(ctx context.Context, req *pb.GetPaymentStatusHistoryRequest) (*pb.GetPaymentStatusHistoryResponse, error) {
	// Same ownership checks as GetPayment: the payment must be this merchant's, in this environment.
	got, err := s.GetPayment(ctx, &pb.GetPaymentRequest{PaymentId: req.PaymentId, MerchantId: req.MerchantId})
	if err != nil {
		return nil, err
	}
	paymentID, _ := uuid.Parse(got.Payment.PaymentId)

	rows, err := s.repo.GetPaymentStateHistory(ctx, paymentID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get payment history")
	}
	entries := make([]*pb.StatusHistoryEntry, 0, len(rows))
	for _, h := range rows {
		entries = append(entries, &pb.StatusHistoryEntry{
			Status: string(h.ToStatus), Reason: h.Reason, RecordedAt: h.CreatedAt.Format(time.RFC3339Nano),
		})
	}
	return &pb.GetPaymentStatusHistoryResponse{Entries: entries}, nil
}

func (s *PaymentReadGrpcServer) GetRefunds(ctx context.Context, req *pb.GetRefundsRequest) (*pb.GetRefundsResponse, error) {
	if err := grpcauth.RequireMerchant(ctx, req.MerchantId); err != nil {
		return nil, status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}

	// Refunds are always listed for one merchant: an empty id would otherwise
	// count every merchant's refunds.
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant id")
	}

	var paymentIDPtr *uuid.UUID
	if req.PaymentId != "" {
		pid, err := uuid.Parse(req.PaymentId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid payment id")
		}
		paymentIDPtr = &pid
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	offset := int(req.Offset)
	if offset < 0 {
		offset = 0
	}

	// Fail closed: without an environment TEST and LIVE refunds would mix.
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	if reqCtx == nil || (reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE") {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	env := reqCtx.Environment

	refunds, err := s.repo.GetRefundsPaginated(ctx, merchantID, env, paymentIDPtr, limit, offset)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get refunds")
	}

	total, err := s.repo.CountRefunds(ctx, merchantID, env, paymentIDPtr)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to count refunds")
	}

	var pbRefunds []*pb.RefundSummary
	for _, r := range refunds {
		pbRefunds = append(pbRefunds, &pb.RefundSummary{
			Id:         r.ID.String(),
			PaymentId:  r.PaymentID.String(),
			MerchantId: r.MerchantID.String(),
			Amount:     r.Amount,
			Currency:   r.Currency,
			Status:     string(r.Status),
			Reason:     r.Reason,

			MerchantAmount: r.MerchantAmount, MerchantCurrency: r.MerchantCurrency,
			CreatedAt: r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt: r.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	return &pb.GetRefundsResponse{
		Refunds: pbRefunds,
		Total:   int32(total),
	}, nil
}

// GetCorridorPayments returns the measured cross-border payments of a range, in
// the caller's environment, for the platform KPIs. Super admins only.
func (s *PaymentReadGrpcServer) GetCorridorPayments(ctx context.Context, req *pb.GetCorridorPaymentsRequest) (*pb.GetCorridorPaymentsResponse, error) {
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	if reqCtx == nil || !slices.Contains(reqCtx.Roles, "SUPER_ADMIN") {
		return nil, status.Error(codes.PermissionDenied, "super admins only")
	}
	if reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE" {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	from, err1 := parseTime(req.FromCreatedAt)
	to, err2 := parseTime(req.ToCreatedAt)
	if err1 != nil || err2 != nil || from == nil || to == nil || !to.After(*from) || to.Sub(*from) > maxStatsRange {
		return nil, status.Error(codes.InvalidArgument, "from_created_at and to_created_at must be RFC 3339, from before to, at most 366 days apart")
	}
	list, truncated, err := s.repo.GetCorridorPayments(ctx, reqCtx.Environment, *from, *to, maxCorridorPayments)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get corridor payments")
	}
	res := &pb.GetCorridorPaymentsResponse{Truncated: truncated}
	for _, p := range list {
		m := &pb.CorridorPayment{
			PaymentId: p.PaymentID, CorridorId: p.CorridorID, Amount: p.Amount, Currency: p.Currency,
			CostKnown: p.CostKnown, CostPpm: p.CostPPM, PaidOut: p.PaidOut, SettlementSeconds: p.SettlementSeconds,
			CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339), CostBasis: p.CostBasis,
		}
		if p.Margin != nil {
			m.MarginKnown, m.Margin = true, *p.Margin
		}
		res.Payments = append(res.Payments, m)
	}
	return res, nil
}

// ListInvoices returns the merchant's monthly invoices, newest first.
func (s *PaymentReadGrpcServer) ListInvoices(ctx context.Context, req *pb.ListInvoicesRequest) (*pb.ListInvoicesResponse, error) {
	if err := grpcauth.RequireMerchant(ctx, req.MerchantId); err != nil {
		return nil, status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant id")
	}
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	if reqCtx == nil || (reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE") {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	list, err := s.invoices.ListInvoices(ctx, merchantID, reqCtx.Environment, maxInvoices)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list invoices")
	}
	res := &pb.ListInvoicesResponse{}
	for _, i := range list {
		inv := &pb.Invoice{
			Id: i.ID.String(), Number: i.Number(), Period: i.Period, IssuedAt: i.IssuedAt.UTC().Format(time.RFC3339),
			Seller: toParty(i.Seller), Buyer: toParty(i.Buyer),
		}
		for _, l := range i.Lines {
			inv.Lines = append(inv.Lines, &pb.InvoiceLine{
				Currency: l.Currency, TaxCountry: l.TaxCountry, Payments: l.Payments, Returned: l.Returned,
				Volume: l.Volume, Fee: l.Fee, Tax: l.Tax,
			})
		}
		res.Invoices = append(res.Invoices, inv)
	}
	return res, nil
}

func toParty(p domain.InvoiceParty) *pb.InvoiceParty {
	return &pb.InvoiceParty{Name: p.Name, Country: p.Country, TaxId: p.TaxID, Address: p.Address}
}

// GetPaymentStats returns the totals for the dashboard home, in the caller's environment.
func (s *PaymentReadGrpcServer) GetPaymentStats(ctx context.Context, req *pb.GetPaymentStatsRequest) (*pb.GetPaymentStatsResponse, error) {
	if err := grpcauth.RequireMerchant(ctx, req.MerchantId); err != nil {
		return nil, status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	// No merchant means the whole platform: super admins only.
	merchantID := uuid.Nil
	if req.MerchantId != "" {
		parsed, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid merchant id")
		}
		merchantID = parsed
	} else if reqCtx == nil || !slices.Contains(reqCtx.Roles, "SUPER_ADMIN") {
		return nil, status.Error(codes.InvalidArgument, "a merchant is required")
	}
	if reqCtx == nil || (reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE") {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	from, err1 := parseTime(req.FromCreatedAt)
	to, err2 := parseTime(req.ToCreatedAt)
	if err1 != nil || err2 != nil || from == nil || to == nil || !to.After(*from) || to.Sub(*from) > maxStatsRange {
		return nil, status.Error(codes.InvalidArgument, "from_created_at and to_created_at must be RFC 3339, from before to, at most 366 days apart")
	}

	st, err := s.repo.GetPaymentStats(ctx, merchantID, reqCtx.Environment, *from, *to)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get payment stats")
	}
	res := &pb.GetPaymentStatsResponse{}
	for _, c := range st.Currencies {
		res.Currencies = append(res.Currencies, &pb.CurrencyStats{
			Currency: c.Currency, SucceededAmount: c.SucceededAmount, SucceededCount: c.SucceededCount,
			RefundedAmount: c.RefundedAmount, FeeAmount: c.FeeAmount,
		})
	}
	for _, c := range st.Statuses {
		res.Statuses = append(res.Statuses, &pb.StatusCount{Status: c.Status, Count: c.Count})
	}
	for _, d := range st.Daily {
		res.Daily = append(res.Daily, &pb.DailyVolume{
			Date: d.Date.Format("2006-01-02"), Currency: d.Currency,
			SucceededAmount: d.SucceededAmount, SucceededCount: d.SucceededCount, TotalCount: d.TotalCount,
		})
	}
	for _, m := range st.Methods {
		res.Methods = append(res.Methods, &pb.MethodStats{
			Method: m.Method, TotalCount: m.TotalCount, SucceededCount: m.SucceededCount, FailedCount: m.FailedCount,
		})
	}
	for _, p := range st.Providers {
		res.Providers = append(res.Providers, &pb.ProviderStats{
			ProviderId: p.ProviderID, TotalCount: p.TotalCount, SucceededCount: p.SucceededCount, FailedCount: p.FailedCount,
		})
	}
	return res, nil
}

func toSummary(p *domain.Payment) *pb.PaymentSummary {
	reconciled := ""
	if p.ReconciledAt != nil {
		reconciled = p.ReconciledAt.UTC().Format(time.RFC3339)
	}
	return &pb.PaymentSummary{
		ReconciledAt:       reconciled,
		PaymentId:          p.ID.String(),
		Status:             string(p.Status),
		Amount:             p.Amount,
		Currency:           p.Currency,
		PaymentMethod:      p.PaymentMethod,
		CreatedAt:          p.CreatedAt.Format(time.RFC3339),
		UpdatedAt:          p.UpdatedAt.Format(time.RFC3339),
		CustomerId:         p.CustomerID,
		MerchantReference:  p.MerchantReference,
		RefundedAmount:     p.RefundedAmount,
		IsCrossBorder:      p.IsCrossBorder,
		SettlementCurrency: p.SettlementCurrency,
		SettlementAmount:   p.SettlementAmount,
		FxRate:             p.FxRate,
		FeeAmount:          p.FeeAmount,
		TaxAmount:          p.TaxAmount,
		SettlementStatus:   p.SettlementStatus,
		PayerCountry:       p.PayerCountry,
	}
}

func parseTime(v string) (*time.Time, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Cursors are opaque to clients: base64url("<created_at RFC3339Nano>|<id>").
func encodeCursor(c domain.PaymentCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func decodeCursor(s string) (*domain.PaymentCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, errors.New("malformed cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return nil, err
	}
	pid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return &domain.PaymentCursor{CreatedAt: t, ID: pid}, nil
}
