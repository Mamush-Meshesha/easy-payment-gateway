package grpc

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

func baselineStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrInvalidBaseline):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrBaselineNotFound), errors.Is(err, engine.ErrUnknownCorridor):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrDuplicateBaseline):
		return status.Error(codes.AlreadyExists, err.Error())
	}
	return status.Error(codes.Internal, "baseline store error")
}

func toPBBaseline(b *engine.KpiBaseline) *pb.KpiBaseline {
	return &pb.KpiBaseline{
		Id: b.ID.String(), CorridorId: b.CorridorID.String(), MinAmount: b.MinAmount, MaxAmount: b.MaxAmount,
		RouteName: b.RouteName, SettlementTimeMinutes: b.SettlementTimeMinutes, TotalCostBps: b.TotalCostBps,
		Source: b.Source, MeasuredOn: b.MeasuredOn, UpdatedBy: b.UpdatedBy, UpdatedAt: b.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *RoutingGrpcServer) ListKpiBaselines(ctx context.Context, _ *pb.ListKpiBaselinesRequest) (*pb.ListKpiBaselinesResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	list, err := st.ListBaselines()
	if err != nil {
		return nil, baselineStatus(err)
	}
	out := &pb.ListKpiBaselinesResponse{}
	for i := range list {
		out.Baselines = append(out.Baselines, toPBBaseline(&list[i]))
	}
	return out, nil
}

func (s *RoutingGrpcServer) UpsertKpiBaseline(ctx context.Context, req *pb.KpiBaseline) (*pb.KpiBaseline, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	corridorID, err := uuid.Parse(req.CorridorId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "corridor_id must be a UUID")
	}
	id := uuid.Nil
	if req.Id != "" {
		if id, err = uuid.Parse(req.Id); err != nil {
			return nil, status.Error(codes.InvalidArgument, "id must be a UUID")
		}
	}
	b, err := st.UpsertBaseline(engine.KpiBaseline{
		ID: id, CorridorID: corridorID, MinAmount: req.MinAmount, MaxAmount: req.MaxAmount,
		RouteName: req.RouteName, SettlementTimeMinutes: req.SettlementTimeMinutes, TotalCostBps: req.TotalCostBps,
		Source: req.Source, MeasuredOn: req.MeasuredOn, UpdatedBy: req.UpdatedBy,
	})
	if err != nil {
		return nil, baselineStatus(err)
	}
	return toPBBaseline(b), nil
}

func (s *RoutingGrpcServer) DeleteKpiBaseline(ctx context.Context, req *pb.DeleteKpiBaselineRequest) (*pb.DeleteKpiBaselineResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "id must be a UUID")
	}
	if err := st.DeleteBaseline(id); err != nil {
		return nil, baselineStatus(err)
	}
	return &pb.DeleteKpiBaselineResponse{}, nil
}
