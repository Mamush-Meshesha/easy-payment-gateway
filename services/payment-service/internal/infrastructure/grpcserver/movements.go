package grpcserver

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/payment-service/internal/domain"
	rpb "payment-gateway/reconciliation-service/proto"
)

const (
	maxMovements  = 500
	maxReconciled = 200
	// settleTime: a change may be committed a little after its time. Newer ones wait for the next call.
	settleTime = 5 * time.Second
)

// MovementGrpcServer serves reconciliation-service (the only caller the service
// policy allows).
type MovementGrpcServer struct {
	rpb.UnimplementedMovementSourceServer
	rpb.UnimplementedReconciledPaymentsServer
	repo domain.MovementRepository
}

func NewMovementGrpcServer(repo domain.MovementRepository) *MovementGrpcServer {
	return &MovementGrpcServer{repo: repo}
}

func (s *MovementGrpcServer) ListMovements(ctx context.Context, req *rpb.ListMovementsRequest) (*rpb.ListMovementsResponse, error) {
	var after time.Time
	if req.After != "" {
		var err error
		if after, err = time.Parse(time.RFC3339Nano, req.After); err != nil {
			return nil, status.Error(codes.InvalidArgument, "after must be RFC 3339")
		}
	}
	if (req.Environment != "TEST" && req.Environment != "LIVE") || req.Limit < 1 || req.Limit > maxMovements {
		return nil, status.Errorf(codes.InvalidArgument, "environment must be TEST or LIVE and limit 1 to %d", maxMovements)
	}
	list, err := s.repo.ListMovements(ctx, req.Environment, after, req.AfterId, time.Now().Add(-settleTime), int(req.Limit))
	if err != nil {
		log.Printf("[ERROR] movements: %v", err)
		return nil, status.Error(codes.Internal, "movements could not be read")
	}
	out := &rpb.ListMovementsResponse{}
	for _, m := range list {
		v := &rpb.Movement{Id: m.ID, Kind: m.Kind, PaymentId: m.PaymentID.String(), CorridorId: m.CorridorID, Partner: m.Partner,
			Out: m.Kind != domain.MovementCollection, Amount: m.Amount, Currency: m.Currency, Failed: m.Failed,
			At: m.At.UTC().Format(time.RFC3339Nano), ChangedAt: m.ChangedAt.UTC().Format(time.RFC3339Nano)}
		own := m.ID
		if m.Kind == domain.MovementReturn {
			own = "" // the payment's own ID means its collection
		}
		for _, ref := range []string{m.Ref1, m.Ref2, own} {
			if ref != "" {
				v.References = append(v.References, ref)
			}
		}
		out.Movements = append(out.Movements, v)
	}
	return out, nil
}

func (s *MovementGrpcServer) MarkReconciled(ctx context.Context, req *rpb.MarkReconciledRequest) (*rpb.MarkReconciledResponse, error) {
	if len(req.Payments) > maxReconciled {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d payments at once", maxReconciled)
	}
	list := make([]domain.ReconciledPayment, 0, len(req.Payments))
	for _, p := range req.Payments {
		id, err1 := uuid.Parse(p.PaymentId)
		at, err2 := time.Parse(time.RFC3339Nano, p.At)
		if err1 != nil || err2 != nil {
			return nil, status.Error(codes.InvalidArgument, "each payment needs its ID and time")
		}
		v := domain.ReconciledPayment{PaymentID: id, At: at}
		for _, c := range p.Costs {
			if (c.Leg != domain.LegCollection && c.Leg != domain.LegPayout) || c.Amount < 0 || len(c.Currency) != 3 {
				return nil, status.Error(codes.InvalidArgument, "a cost needs its leg, amount and currency")
			}
			v.Costs = append(v.Costs, domain.LegCost{Leg: c.Leg, Amount: c.Amount, Currency: c.Currency})
		}
		list = append(list, v)
	}
	if err := s.repo.MarkReconciled(ctx, list); err != nil {
		log.Printf("[ERROR] mark reconciled: %v", err)
		return nil, status.Error(codes.Internal, "the payments could not be marked")
	}
	return &rpb.MarkReconciledResponse{}, nil
}
