package grpcserver

import (
	"context"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	rpb "payment-gateway/reconciliation-service/proto"
	"payment-gateway/settlement-service/internal/domain"
)

const (
	maxMovements = 500
	// settleTime: a change may be committed a little after its time. Newer ones wait for the next call.
	settleTime = 5 * time.Second
)

// MovementGrpcServer lists ended payouts for reconciliation-service (the only
// caller the service policy allows).
type MovementGrpcServer struct {
	rpb.UnimplementedMovementSourceServer
	repo domain.PayoutRepository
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
	list, err := s.repo.ListEndedPayouts(ctx, req.Environment, after, req.AfterId, time.Now().Add(-settleTime), int(req.Limit))
	if err != nil {
		log.Printf("[ERROR] movements: %v", err)
		return nil, status.Error(codes.Internal, "movements could not be read")
	}
	out := &rpb.ListMovementsResponse{}
	for _, p := range list {
		at := p.UpdatedAt.UTC().Format(time.RFC3339Nano)
		v := &rpb.Movement{Id: p.ID.String(), Kind: "PAYOUT", Partner: p.SentTo(), Out: true, Amount: p.Amount, Currency: p.Currency,
			References: []string{p.ID.String()}, Failed: p.Status != domain.StateCompleted, At: at, ChangedAt: at}
		if p.ProviderReference != "" {
			v.References = append(v.References, p.ProviderReference)
		}
		if p.PaymentID != nil {
			v.PaymentId = p.PaymentID.String()
		}
		out.Movements = append(out.Movements, v)
	}
	return out, nil
}
