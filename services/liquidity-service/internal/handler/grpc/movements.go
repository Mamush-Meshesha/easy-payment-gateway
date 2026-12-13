package grpc

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/liquidity-service/internal/engine"
	rpb "payment-gateway/reconciliation-service/proto"
)

const (
	maxMovements = 500
	// settleTime: a change may be committed a little after its time. Newer ones wait for the next call.
	settleTime = 5 * time.Second
)

// Movements serves reconciliation-service (the only caller the service policy allows).
type Movements struct {
	rpb.UnimplementedMovementSourceServer
	engine *engine.Engine
}

func NewMovements(e *engine.Engine) *Movements { return &Movements{engine: e} }

func (s *Movements) ListMovements(ctx context.Context, req *rpb.ListMovementsRequest) (*rpb.ListMovementsResponse, error) {
	var after time.Time
	if req.After != "" {
		var err error
		if after, err = time.Parse(time.RFC3339Nano, req.After); err != nil {
			return nil, status.Error(codes.InvalidArgument, "after must be RFC 3339")
		}
	}
	if req.Limit < 1 || req.Limit > maxMovements {
		return nil, status.Errorf(codes.InvalidArgument, "limit must be 1 to %d", maxMovements)
	}
	list, err := s.engine.Movements(ctx, req.Environment, after, req.AfterId, time.Now().Add(-settleTime), int(req.Limit))
	if err != nil {
		return nil, toStatus(err)
	}
	out := &rpb.ListMovementsResponse{}
	for _, m := range list {
		at := m.ChangedAt.UTC().Format(time.RFC3339Nano)
		v := &rpb.Movement{Id: m.ID, Kind: "TRANSFER", Partner: m.Bank, Out: m.Out, Amount: m.Amount, Currency: m.Currency, At: at, ChangedAt: at}
		if m.PaymentID != nil {
			v.Kind, v.PaymentId = "SETTLEMENT", m.PaymentID.String()
		}
		for _, ref := range []string{m.MessageID, m.Reference} {
			if ref != "" {
				v.References = append(v.References, ref)
			}
		}
		out.Movements = append(out.Movements, v)
	}
	return out, nil
}
