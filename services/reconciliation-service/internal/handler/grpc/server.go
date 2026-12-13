package grpc

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/reconciliation-service/internal/engine"
	"payment-gateway/reconciliation-service/internal/statement"
	pb "payment-gateway/reconciliation-service/proto"
)

type Server struct {
	pb.UnimplementedReconciliationServiceServer
	engine *engine.Engine
}

func NewServer(e *engine.Engine) *Server { return &Server{engine: e} }

func toStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrInvalid), errors.Is(err, statement.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrCovered), errors.Is(err, engine.ErrDecided), errors.Is(err, engine.ErrSameOne), errors.Is(err, engine.ErrNoPull):
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	log.Printf("[ERROR] reconciliation: %v", err)
	return status.Error(codes.Internal, "internal error")
}

func when(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func key(k *pb.AccountKey) engine.Key {
	return engine.Key{Environment: k.GetEnvironment(), Partner: k.GetPartner(), Currency: k.GetCurrency()}
}

func toKey(env, partner, currency string) *pb.AccountKey {
	return &pb.AccountKey{Environment: env, Partner: partner, Currency: currency}
}

func id(v string) (uuid.UUID, error) {
	u, err := uuid.Parse(v)
	if err != nil {
		return u, status.Error(codes.InvalidArgument, "invalid id")
	}
	return u, nil
}

// moment reads an optional time.
func moment(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return t, status.Error(codes.InvalidArgument, "times are RFC 3339")
	}
	return t, nil
}

func toAccount(v *engine.AccountView) *pb.Account {
	out := &pb.Account{Key: toKey(v.Environment, v.Partner, v.Currency), Format: v.Format, LateAfterHours: int32(v.LateAfterHours), Pull: v.Pull,
		StartsAt: when(v.StartsAt), CoveredTo: when(v.CoveredTo), BookBalance: v.Opening + v.Net, OpenBreaks: int32(v.OpenBreaks), Waiting: int32(v.Waiting),
		OldestWaiting: when(v.Oldest), Problem: v.Problem}
	if v.Closing != nil {
		out.StatementBalance, out.BalanceGiven = *v.Closing, true
	}
	if v.Ledger != nil {
		out.LedgerBalance, out.LedgerKnown = *v.Ledger, true
	}
	return out
}

func (s *Server) ListAccounts(ctx context.Context, r *pb.ListAccountsRequest) (*pb.ListAccountsResponse, error) {
	list, err := s.engine.Accounts(ctx, r.Environment)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListAccountsResponse{}
	for i := range list {
		out.Accounts = append(out.Accounts, toAccount(&list[i]))
	}
	return out, nil
}

func (s *Server) SaveAccount(ctx context.Context, r *pb.SaveAccountRequest) (*pb.Account, error) {
	v, err := s.engine.SaveAccount(ctx, engine.Account{Key: key(r.Key), Format: r.Format, LateAfterHours: int(r.LateAfterHours), Pull: r.Pull, UpdatedBy: r.ActorId})
	if err != nil {
		return nil, toStatus(err)
	}
	return toAccount(v), nil
}

func toStatement(v *engine.Statement, breaks int64) *pb.Statement {
	out := &pb.Statement{Id: v.ID.String(), Key: toKey(v.Environment, v.Partner, v.Currency), Source: v.Source, FileName: v.FileName, From: when(&v.From), To: when(&v.To),
		Lines: int32(v.Lines), Matched: int32(v.Matched), Breaks: int32(breaks), Difference: v.Difference, ActorId: v.ActorID, CreatedAt: when(&v.CreatedAt)}
	if v.Closing != nil {
		out.ClosingBalance, out.ClosingGiven = *v.Closing, true
	}
	return out
}

// one returns a statement as the list has it, with its breaks.
func (s *Server) one(ctx context.Context, v *engine.Statement, err error) (*pb.Statement, error) {
	if err != nil {
		return nil, toStatus(err)
	}
	list, err := s.engine.Statements(ctx, v.Environment, v.Partner, v.Currency, 100)
	if err != nil {
		return nil, toStatus(err)
	}
	for i := range list {
		if list[i].ID == v.ID {
			return toStatement(v, list[i].Breaks), nil
		}
	}
	return toStatement(v, 0), nil
}

func (s *Server) LoadStatement(ctx context.Context, r *pb.LoadStatementRequest) (*pb.Statement, error) {
	from, err := moment(r.From)
	if err != nil {
		return nil, err
	}
	to, err := moment(r.To)
	if err != nil {
		return nil, err
	}
	v, err := s.engine.Load(ctx, engine.File{Key: key(r.Key), Name: r.FileName, Content: r.Content, From: from, To: to, Opening: r.OpeningBalance,
		Closing: r.ClosingBalance, Actor: r.ActorId})
	return s.one(ctx, v, err)
}

func (s *Server) FetchStatement(ctx context.Context, r *pb.FetchStatementRequest) (*pb.Statement, error) {
	v, err := s.engine.Fetch(ctx, key(r.Key), time.Now(), r.ActorId)
	return s.one(ctx, v, err)
}

func (s *Server) ListStatements(ctx context.Context, r *pb.ListStatementsRequest) (*pb.ListStatementsResponse, error) {
	list, err := s.engine.Statements(ctx, r.Environment, r.Partner, r.Currency, int(r.Limit))
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListStatementsResponse{}
	for i := range list {
		out.Statements = append(out.Statements, toStatement(&list[i].Statement, list[i].Breaks))
	}
	return out, nil
}

func toBreak(b *engine.Break) *pb.Break {
	return &pb.Break{Id: b.ID.String(), Key: toKey(b.Environment, b.Partner, b.Currency), Kind: b.Kind, Status: b.Status, MovementKind: b.Movement, PaymentId: b.PaymentID,
		Reference: b.Reference, Out: b.Out, OurAmount: b.Ours, TheirAmount: b.Theirs, Summary: b.Summary, AssigneeId: b.AssigneeID, Proposal: b.Proposal,
		ProposedBy: b.ProposedBy, Resolution: b.Resolution, ResolvedBy: b.ResolvedBy, OccurredAt: when(&b.OccurredAt), CreatedAt: when(&b.CreatedAt), ClosedAt: when(b.ClosedAt)}
}

func (s *Server) ListBreaks(ctx context.Context, r *pb.ListBreaksRequest) (*pb.ListBreaksResponse, error) {
	list, total, err := s.engine.Breaks(ctx, engine.BreakQuery{Environment: r.Environment, Status: r.Status, Kind: r.Kind, Partner: r.Partner, Limit: int(r.Limit), Offset: int(r.Offset)})
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListBreaksResponse{Total: int32(total)}
	for i := range list {
		out.Breaks = append(out.Breaks, toBreak(&list[i]))
	}
	return out, nil
}

// whole is a break with its events and what can be decided.
func (s *Server) whole(ctx context.Context, b *engine.Break, err error) (*pb.Break, error) {
	if err != nil {
		return nil, toStatus(err)
	}
	events, err := s.engine.Events(ctx, b.ID)
	if err != nil {
		return nil, toStatus(err)
	}
	out := toBreak(b)
	out.Decisions = b.Decisions()
	for _, e := range events {
		out.Events = append(out.Events, &pb.BreakEvent{Kind: e.Kind, ActorId: e.ActorID, Text: e.Text, At: when(&e.At)})
	}
	return out, nil
}

func (s *Server) GetBreak(ctx context.Context, r *pb.GetBreakRequest) (*pb.Break, error) {
	u, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	b, err := s.engine.Break(ctx, u)
	return s.whole(ctx, b, err)
}

func (s *Server) AssignBreak(ctx context.Context, r *pb.AssignBreakRequest) (*pb.Break, error) {
	u, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	b, err := s.engine.Assign(ctx, u, r.AssigneeId, r.ActorId)
	return s.whole(ctx, b, err)
}

func (s *Server) AddBreakNote(ctx context.Context, r *pb.AddBreakNoteRequest) (*pb.Break, error) {
	u, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	b, err := s.engine.Note(ctx, u, r.Text, r.ActorId)
	return s.whole(ctx, b, err)
}

func (s *Server) DecideBreak(ctx context.Context, r *pb.DecideBreakRequest) (*pb.Break, error) {
	u, err := id(r.Id)
	if err != nil {
		return nil, err
	}
	b, err := s.engine.Decide(ctx, u, r.Decision, r.Reason, r.ActorId)
	return s.whole(ctx, b, err)
}

func (s *Server) GetProof(ctx context.Context, r *pb.GetProofRequest) (*pb.GetProofResponse, error) {
	from, err := moment(r.From)
	if err != nil {
		return nil, err
	}
	to, err := moment(r.To)
	if err != nil {
		return nil, err
	}
	rows, err := s.engine.Proof(ctx, r.Environment, from, to)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.GetProofResponse{}
	for _, v := range rows {
		out.Rows = append(out.Rows, &pb.ProofRow{Day: v.Day, CorridorId: v.CorridorID, Payments: v.Payments, Reconciled: v.Reconciled, Clean: v.Clean, Broken: v.Broken, Waiting: v.Unsettled})
	}
	return out, nil
}
