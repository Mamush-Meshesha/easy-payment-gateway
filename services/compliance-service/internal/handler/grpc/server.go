package grpc

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/compliance-service/internal/engine"
	pb "payment-gateway/compliance-service/proto"
)

type Server struct {
	pb.UnimplementedComplianceServiceServer
	engine *engine.Engine
}

func NewServer(e *engine.Engine) *Server { return &Server{engine: e} }

func toStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrDecided), errors.Is(err, engine.ErrSameOne), errors.Is(err, engine.ErrShrunk):
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	log.Printf("[ERROR] compliance: %v", err)
	return status.Error(codes.Internal, "internal error")
}

func when(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func id(v string) (uuid.UUID, error) {
	u, err := uuid.Parse(v)
	if err != nil {
		return u, status.Error(codes.InvalidArgument, "invalid id")
	}
	return u, nil
}

func toPerson(p *pb.Person) engine.Person {
	return engine.Person{Name: strings.TrimSpace(p.GetName()), BirthDate: strings.TrimSpace(p.GetBirthDate()), Address: strings.TrimSpace(p.GetAddress()),
		IDNumber: strings.TrimSpace(p.GetIdNumber()), Phone: strings.TrimSpace(p.GetPhone())}
}

func (s *Server) CheckPayment(ctx context.Context, r *pb.CheckPaymentRequest) (*pb.CheckPaymentResponse, error) {
	payment, err := id(r.PaymentId)
	if err != nil {
		return nil, err
	}
	c, err := s.engine.CheckPayment(ctx, engine.PaymentRequest{
		PaymentID: payment, Environment: r.Environment, MerchantID: r.MerchantId, Payer: toPerson(r.Payer), PayerCountry: r.PayerCountry,
		Amount: r.Amount, Currency: r.Currency, CrossBorder: r.CrossBorder, MerchantAmount: r.MerchantAmount, MerchantCurrency: r.MerchantCurrency, ReviewReason: r.ReviewReason,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.CheckPaymentResponse{Action: c.Action, Code: c.Code, Message: c.Message, Missing: c.Missing}
	if c.CaseID != nil {
		out.CaseId = c.CaseID.String()
	}
	return out, nil
}

func (s *Server) CheckLimit(ctx context.Context, r *pb.CheckLimitRequest) (*pb.CheckLimitResponse, error) {
	message, err := s.engine.CheckLimit(ctx, r.Environment, r.MerchantId, r.MerchantAmount, r.MerchantCurrency)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.CheckLimitResponse{Allowed: message == "", Message: message}
	if r.PayerCountry != "" {
		if out.PayerDetails, err = s.engine.PayerDetails(ctx, r.Environment, r.PayerCountry, r.Currency, r.Amount); err != nil {
			return nil, toStatus(err)
		}
	}
	return out, nil
}

func (s *Server) CheckMerchant(ctx context.Context, r *pb.CheckMerchantRequest) (*pb.CheckMerchantResponse, error) {
	clear, against, err := s.engine.CheckMerchantID(ctx, r.MerchantId)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.CheckMerchantResponse{Clear: clear}
	if against != nil {
		out.CaseId = against.String()
	}
	return out, nil
}

func toPBList(l *engine.List) *pb.SanctionsList {
	return &pb.SanctionsList{Code: l.Code, Name: l.Name, Kind: l.Kind, Format: l.Format, Url: l.URL, Countries: l.Countries, MaxAgeHours: int32(l.MaxAgeHours),
		Threshold: int32(l.Threshold), Enabled: l.Enabled, Version: l.Version, Entries: int32(l.Entries), CheckedAt: when(l.CheckedAt), LastError: l.LastError,
		Stale: l.Stale(time.Now()), ActorId: l.UpdatedBy}
}

func (s *Server) ListLists(ctx context.Context, _ *pb.ListListsRequest) (*pb.ListListsResponse, error) {
	all, err := s.engine.Lists(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListListsResponse{}
	for i := range all {
		out.Lists = append(out.Lists, toPBList(&all[i]))
	}
	return out, nil
}

func (s *Server) SaveList(ctx context.Context, r *pb.SanctionsList) (*pb.SanctionsList, error) {
	l, err := s.engine.SaveList(ctx, engine.List{Code: r.Code, Name: r.Name, Kind: r.Kind, Format: r.Format, URL: r.Url, Countries: r.Countries,
		MaxAgeHours: int(r.MaxAgeHours), Threshold: int(r.Threshold), Enabled: r.Enabled}, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return toPBList(l), nil
}

func (s *Server) RefreshList(ctx context.Context, r *pb.RefreshListRequest) (*pb.SanctionsList, error) {
	l, err := s.engine.Refresh(ctx, r.Code, r.Content, r.AcceptSmaller, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return toPBList(l), nil
}

func toPBMatches(all []engine.Match) []*pb.Match {
	out := make([]*pb.Match, 0, len(all))
	for _, m := range all {
		v := &pb.Match{ListCode: m.ListCode, Ref: m.Ref, Name: m.Name, Programme: m.Programme, Score: int32(m.Score)}
		for _, y := range m.BirthYears {
			v.BirthYears = append(v.BirthYears, int32(y))
		}
		out = append(out, v)
	}
	return out
}

// maxFound keeps an answer for a common name readable.
const maxFound = 100

func (s *Server) SearchName(_ context.Context, r *pb.SearchNameRequest) (*pb.SearchNameResponse, error) {
	if strings.TrimSpace(r.Name) == "" || len(r.Name) > 300 {
		return nil, status.Error(codes.InvalidArgument, "a name is required")
	}
	found := s.engine.Search(engine.Person{Name: r.Name, BirthDate: r.BirthDate})
	return &pb.SearchNameResponse{Matches: toPBMatches(found[:min(len(found), maxFound)])}, nil
}

func toPBCase(k *engine.Case) *pb.Case {
	out := &pb.Case{Id: k.ID.String(), Environment: k.Environment, Kind: k.Kind, Subject: k.Subject, MerchantId: k.MerchantID, Amount: k.Amount,
		Currency: k.Currency, Held: k.Held, Status: k.Status, Proposed: k.Proposed, ProposedBy: k.ProposedBy, AssigneeId: k.AssigneeID,
		CreatedAt: when(&k.CreatedAt), ClosedAt: when(k.ClosedAt), Summary: k.Summary}
	if k.PaymentID != nil {
		out.PaymentId = k.PaymentID.String()
	}
	return out
}

func (s *Server) ListCases(ctx context.Context, r *pb.ListCasesRequest) (*pb.ListCasesResponse, error) {
	all, total, err := s.engine.Cases(ctx, engine.CaseQuery{Environment: r.Environment, Status: r.Status, AssigneeID: r.AssigneeId, Limit: int(r.Limit), Offset: int(r.Offset)})
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListCasesResponse{Total: int32(total)}
	for i := range all {
		out.Cases = append(out.Cases, toPBCase(&all[i]))
	}
	return out, nil
}

func view(v *engine.CaseView, err error) (*pb.Case, error) {
	if err != nil {
		return nil, toStatus(err)
	}
	out, p := toPBCase(&v.Case), v.Facts.Person
	out.NeedsSecond, out.Matches, out.Rules = v.NeedsSecond, toPBMatches(v.Facts.Matches), v.Facts.Rules
	out.Person = &pb.Person{Name: p.Name, BirthDate: p.BirthDate, Address: p.Address, IdNumber: p.IDNumber, Phone: p.Phone}
	for _, e := range v.Events {
		out.Events = append(out.Events, &pb.CaseEvent{Kind: e.Kind, ActorId: e.ActorID, Text: e.Text, At: when(&e.At)})
	}
	return out, nil
}

func (s *Server) GetCase(ctx context.Context, r *pb.GetCaseRequest) (*pb.Case, error) {
	k, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	if r.ActorId == "" {
		return nil, status.Error(codes.InvalidArgument, "who looks at it is required")
	}
	return view(s.engine.Case(ctx, k, r.ActorId))
}

func (s *Server) AssignCase(ctx context.Context, r *pb.AssignCaseRequest) (*pb.Case, error) {
	k, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	return view(s.engine.Assign(ctx, k, r.AssigneeId, r.ActorId))
}

func (s *Server) AddCaseNote(ctx context.Context, r *pb.AddCaseNoteRequest) (*pb.Case, error) {
	k, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	return view(s.engine.Note(ctx, k, r.Text, r.ActorId))
}

func (s *Server) DecideCase(ctx context.Context, r *pb.DecideCaseRequest) (*pb.Case, error) {
	k, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	return view(s.engine.Decide(ctx, k, r.Decision, r.Reason, r.ActorId))
}

func toPBRule(r *engine.Rule) *pb.MonitoringRule {
	return &pb.MonitoringRule{Kind: r.Kind, Name: r.Name, Count: int32(r.Count), WindowMinutes: int32(r.WindowMinutes), WithinPercent: int32(r.WithinPercent),
		RoundTo: r.RoundTo, Score: int32(r.Score), Enabled: r.Enabled, ActorId: r.UpdatedBy}
}

func toPBCountry(r *engine.CountryRule) *pb.CountryRule {
	return &pb.CountryRule{Country: r.Country, Currency: r.Currency, TravelFrom: r.TravelFrom, LargeFrom: r.LargeFrom, SecondFrom: r.SecondFrom,
		RetentionDays: int32(r.RetentionDays), ActorId: r.UpdatedBy}
}

func toPBTier(l *engine.TierLimit) *pb.TierLimit {
	return &pb.TierLimit{Country: l.Country, Tier: int32(l.Tier), Currency: l.Currency, PerPayment: l.PerPayment, PerMonth: l.PerMonth, ActorId: l.UpdatedBy}
}

func toPBFormat(f *engine.ReportFormat) *pb.ReportFormat {
	out := &pb.ReportFormat{Country: f.Country, Kind: f.Kind, Delimiter: f.Delimiter, DateFormat: f.DateFormat, ActorId: f.UpdatedBy}
	for _, c := range f.Columns {
		out.Columns = append(out.Columns, &pb.ReportColumn{Header: c.Header, Field: c.Field, Required: c.Required})
	}
	return out
}

func (s *Server) GetPolicy(ctx context.Context, _ *pb.GetPolicyRequest) (*pb.Policy, error) {
	p, err := s.engine.Policy(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.Policy{AlertScore: int32(p.AlertScore), HoldScore: int32(p.HoldScore), ReportFields: map[string]string{}}
	for i := range p.Rules {
		out.Rules = append(out.Rules, toPBRule(&p.Rules[i]))
	}
	for i := range p.Countries {
		out.Countries = append(out.Countries, toPBCountry(&p.Countries[i]))
	}
	for i := range p.Tiers {
		out.Tiers = append(out.Tiers, toPBTier(&p.Tiers[i]))
	}
	for i := range p.Formats {
		out.Formats = append(out.Formats, toPBFormat(&p.Formats[i]))
	}
	for kind, fields := range engine.ReportFields {
		for _, f := range fields {
			out.ReportFields[f] = strings.TrimPrefix(out.ReportFields[f]+","+kind, ",")
		}
	}
	return out, nil
}

func (s *Server) SaveRule(ctx context.Context, r *pb.MonitoringRule) (*pb.MonitoringRule, error) {
	v, err := s.engine.SaveRule(ctx, engine.Rule{Kind: r.Kind, Name: r.Name, Count: int(r.Count), WindowMinutes: int(r.WindowMinutes),
		WithinPercent: int(r.WithinPercent), RoundTo: r.RoundTo, Score: int(r.Score), Enabled: r.Enabled}, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return toPBRule(v), nil
}

func (s *Server) SaveCountryRule(ctx context.Context, r *pb.CountryRule) (*pb.CountryRule, error) {
	v, err := s.engine.SaveCountryRule(ctx, engine.CountryRule{Country: r.Country, Currency: r.Currency, TravelFrom: r.TravelFrom, LargeFrom: r.LargeFrom,
		SecondFrom: r.SecondFrom, RetentionDays: int(r.RetentionDays)}, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return toPBCountry(v), nil
}

func (s *Server) SaveTierLimit(ctx context.Context, r *pb.TierLimit) (*pb.TierLimit, error) {
	v, err := s.engine.SaveTierLimit(ctx, engine.TierLimit{Country: r.Country, Tier: int(r.Tier), Currency: r.Currency, PerPayment: r.PerPayment, PerMonth: r.PerMonth}, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return toPBTier(v), nil
}

func (s *Server) SaveReportFormat(ctx context.Context, r *pb.ReportFormat) (*pb.ReportFormat, error) {
	f := engine.ReportFormat{Country: r.Country, Kind: r.Kind, Delimiter: r.Delimiter, DateFormat: r.DateFormat}
	for _, c := range slices.DeleteFunc(r.Columns, func(c *pb.ReportColumn) bool { return c == nil }) {
		f.Columns = append(f.Columns, engine.ReportColumn{Header: c.Header, Field: c.Field, Required: c.Required})
	}
	v, err := s.engine.SaveReportFormat(ctx, f, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return toPBFormat(v), nil
}

func (s *Server) ExportReport(ctx context.Context, r *pb.ExportReportRequest) (*pb.ExportReportResponse, error) {
	from, err1 := time.Parse(time.RFC3339, r.From)
	to, err2 := time.Parse(time.RFC3339, r.To)
	if err1 != nil || err2 != nil {
		return nil, status.Error(codes.InvalidArgument, "from and to must be RFC 3339")
	}
	f, err := s.engine.Export(ctx, r.Environment, r.Country, r.Kind, from, to, r.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.ExportReportResponse{FileName: f.Name, Content: f.Content, Rows: int32(f.Rows), Problems: f.Problems}, nil
}
