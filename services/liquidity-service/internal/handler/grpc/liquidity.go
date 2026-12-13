package grpc

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/liquidity-service/internal/engine"
	pb "payment-gateway/liquidity-service/proto"
)

// Server is the admin console's view; only admin-service may call it.
type Server struct {
	pb.UnimplementedLiquidityServiceServer
	engine *engine.Engine
}

func NewServer(e *engine.Engine) *Server { return &Server{engine: e} }

func toStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrPoolNotFound), errors.Is(err, engine.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrReportsBalance), errors.Is(err, engine.ErrWithBank):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, engine.ErrAlreadyResolved):
		return status.Error(codes.AlreadyExists, err.Error())
	}
	log.Printf("[ERROR] liquidity: %v", err)
	return status.Error(codes.Internal, "internal error")
}

func when(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func toPBPool(v *engine.PoolView) *pb.Pool {
	return &pb.Pool{
		Id: v.ID.String(), Environment: v.Environment, Country: v.Country, Currency: v.Currency, Partner: v.Partner,
		MinBalance: v.MinBalance, TargetBalance: v.TargetBalance, MaxBalance: v.MaxBalance, Enabled: v.Enabled,
		Balance: v.Balance, BalanceAt: when(v.BalanceAt), Committed: v.Committed, Available: v.Available, State: v.State,
		ReportsBalance: v.ReportsBalance, ActorId: v.UpdatedBy,
	}
}

func (s *Server) ListPools(ctx context.Context, req *pb.ListPoolsRequest) (*pb.ListPoolsResponse, error) {
	pools, err := s.engine.ListPools(ctx, req.Environment)
	if err != nil {
		return nil, toStatus(err)
	}
	waiting, err := s.engine.ListWaiting(ctx, req.Environment)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListPoolsResponse{}
	for i := range pools {
		out.Pools = append(out.Pools, toPBPool(&pools[i]))
	}
	for _, w := range waiting {
		out.Waiting = append(out.Waiting, &pb.Waiting{Country: w.DstCountry, Currency: w.DstCurrency, Amount: w.Amount, Payments: w.Payments, Oldest: when(&w.Oldest)})
	}
	return out, nil
}

func (s *Server) SavePool(ctx context.Context, req *pb.Pool) (*pb.Pool, error) {
	v, err := s.engine.SavePool(ctx, engine.Pool{
		Environment: req.Environment, Country: req.Country, Currency: req.Currency, Partner: req.Partner,
		MinBalance: req.MinBalance, TargetBalance: req.TargetBalance, MaxBalance: req.MaxBalance, Enabled: req.Enabled, UpdatedBy: req.ActorId,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[LIQUIDITY] pool %s %s %s at %s saved by %q: min %d target %d max %d, enabled %v", v.Environment, v.Country, v.Currency, v.Partner, req.ActorId, v.MinBalance, v.TargetBalance, v.MaxBalance, v.Enabled)
	return toPBPool(v), nil
}

func (s *Server) RecordBalance(ctx context.Context, req *pb.RecordBalanceRequest) (*pb.Pool, error) {
	id, err := uuid.Parse(req.PoolId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid pool_id")
	}
	v, err := s.engine.RecordBalance(ctx, id, req.Balance, req.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[LIQUIDITY] balance of pool %s set to %d by %q", id, req.Balance, req.ActorId)
	return toPBPool(v), nil
}

func toPBInstruction(i *engine.Instruction) *pb.Instruction {
	return &pb.Instruction{
		Id: i.ID.String(), Environment: i.Environment, FromCountry: i.FromCountry, FromCurrency: i.FromCurrency, FromAmount: i.FromAmount,
		ToCountry: i.ToCountry, ToCurrency: i.ToCurrency, ToAmount: i.ToAmount, Route: i.Route, Status: i.Status, Payments: i.Payments,
		Reference: i.Reference, SoldAmount: i.SoldAmount, BoughtAmount: i.BoughtAmount, ResolvedBy: i.ResolvedBy,
		ResolvedAt: when(i.ResolvedAt), CreatedAt: when(&i.CreatedAt),
		SentAt: when(i.SentAt), BankStatus: i.BankStatus, BankReason: i.BankReason, SendProblem: i.SendProblem, SettleAt: when(i.SettleAt),
	}
}

func (s *Server) ListInstructions(ctx context.Context, req *pb.ListInstructionsRequest) (*pb.ListInstructionsResponse, error) {
	list, err := s.engine.ListInstructions(ctx, req.Environment, req.Status, int(req.Limit))
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListInstructionsResponse{}
	for i := range list {
		out.Instructions = append(out.Instructions, toPBInstruction(&list[i]))
	}
	return out, nil
}

func (s *Server) ResolveInstruction(ctx context.Context, req *pb.ResolveInstructionRequest) (*pb.Instruction, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil || (req.Outcome != engine.StatusConfirmed && req.Outcome != engine.StatusRejected) {
		return nil, status.Error(codes.InvalidArgument, "id and an outcome of CONFIRMED or REJECTED are required")
	}
	i, err := s.engine.Resolve(ctx, engine.Resolution{
		ID: id, Confirmed: req.Outcome == engine.StatusConfirmed, Reference: req.Reference,
		SoldAmount: req.SoldAmount, BoughtAmount: req.BoughtAmount, Actor: req.ActorId,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[LIQUIDITY] instruction %s %s by %q (%s)", i.ID, i.Status, req.ActorId, i.Reference)
	return toPBInstruction(i), nil
}

func toPBAccount(a *engine.BankAccount) *pb.BankAccount {
	return &pb.BankAccount{Environment: a.Environment, Country: a.Country, Currency: a.Currency, Name: a.Name, Bic: a.BIC, Account: a.Account, OpensAt: a.OpensAt, CutOff: a.CutOff, ActorId: a.UpdatedBy}
}

func (s *Server) ListBankAccounts(ctx context.Context, req *pb.ListBankAccountsRequest) (*pb.ListBankAccountsResponse, error) {
	list, err := s.engine.ListAccounts(ctx, req.Environment)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListBankAccountsResponse{}
	for i := range list {
		out.Accounts = append(out.Accounts, toPBAccount(&list[i]))
	}
	return out, nil
}

func (s *Server) SaveBankAccount(ctx context.Context, req *pb.BankAccount) (*pb.BankAccount, error) {
	a, err := s.engine.SaveAccount(ctx, engine.BankAccount{
		Environment: req.Environment, Country: req.Country, Currency: req.Currency, Name: req.Name, BIC: req.Bic, Account: req.Account, OpensAt: req.OpensAt, CutOff: req.CutOff, UpdatedBy: req.ActorId,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[LIQUIDITY] bank account %s %s %s set to BIC %s by %q", a.Environment, a.Country, a.Currency, a.BIC, req.ActorId)
	return toPBAccount(a), nil
}
