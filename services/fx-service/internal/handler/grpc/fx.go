package grpc

import (
	"context"
	"errors"
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/fx-service/internal/engine"
	pb "payment-gateway/fx-service/proto"
)

type FxGrpcServer struct {
	pb.UnimplementedFxServiceServer
	engine *engine.FXEngine
}

func NewFxGrpcServer(e *engine.FXEngine) *FxGrpcServer {
	return &FxGrpcServer{engine: e}
}

func toStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrUnsupportedCurrencyPair):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrRateStale), errors.Is(err, engine.ErrTooFewSources), errors.Is(err, engine.ErrNoSpread),
		errors.Is(err, engine.ErrNoOfficialRate), errors.Is(err, engine.ErrPositionLimit), errors.Is(err, engine.ErrNoPositionLimit):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, engine.ErrInvalidRate), errors.Is(err, engine.ErrInvalidSpread), errors.Is(err, engine.ErrInvalidLimit), errors.Is(err, engine.ErrAmountTooSmall), errors.Is(err, engine.ErrRateLockMismatch):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrRateLockNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrRateLockUsed):
		return status.Error(codes.AlreadyExists, err.Error())
	default:
		log.Printf("[FX] internal error: %v", err)
		return status.Error(codes.Internal, "fx engine error")
	}
}

func (s *FxGrpcServer) GetExchangeRate(ctx context.Context, req *pb.GetExchangeRateRequest) (*pb.GetExchangeRateResponse, error) {
	if req.SourceCurrency == "" || req.TargetCurrency == "" {
		return nil, status.Error(codes.InvalidArgument, "source and target currencies are required")
	}
	q, err := s.engine.GetRate(req.SourceCurrency, req.TargetCurrency)
	if err != nil {
		return nil, toStatus(err)
	}
	rate, _ := q.BaseRate.Float64()
	return &pb.GetExchangeRateResponse{
		Rate:        rate,
		RateDecimal: engine.RateString(q.BaseRate),
		Timestamp:   q.UpdatedAt.Unix(),
		Provider:    q.Source,
	}, nil
}

func (s *FxGrpcServer) LockExchangeRate(ctx context.Context, req *pb.LockExchangeRateRequest) (*pb.LockExchangeRateResponse, error) {
	if req.SourceCurrency == "" || req.TargetCurrency == "" {
		return nil, status.Error(codes.InvalidArgument, "source and target currencies are required")
	}
	official := make([]engine.OfficialRate, 0, len(req.OfficialRates))
	for _, o := range req.OfficialRates {
		official = append(official, engine.OfficialRate{Currency: o.Currency, Source: o.Source})
	}
	lock, err := s.engine.LockRate(ctx, engine.LockRequest{
		Official:   official,
		CorridorID: req.CorridorId, Environment: req.Environment, Source: req.SourceCurrency, Target: req.TargetCurrency, Amount: req.Amount, TargetAmount: req.TargetAmount,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	q, _ := engine.ParseRate(lock.EffectiveRate)
	rate, _ := q.Float64()
	shown := make([]*pb.OfficialRate, 0, len(lock.Official))
	for _, o := range lock.Official {
		shown = append(shown, &pb.OfficialRate{Currency: o.Currency, Source: o.Source, Rate: o.Rate})
	}
	return &pb.LockExchangeRateResponse{
		OfficialRates:   shown,
		Amount:          lock.AmountMinor,
		LockId:          lock.LockID,
		Rate:            rate,
		RateDecimal:     lock.EffectiveRate,
		ConvertedAmount: lock.ConvertedMinor,
		SpreadCost:      lock.SpreadCost,
		Pivot:           lock.Pivot,
		ExpiresAt:       lock.ExpiresAt.Unix(),
	}, nil
}

func (s *FxGrpcServer) ConsumeExchangeRateLock(ctx context.Context, req *pb.ConsumeExchangeRateLockRequest) (*pb.ConsumeExchangeRateLockResponse, error) {
	lock, err := s.engine.ConsumeLock(req.LockId, req.CorridorId, req.SourceCurrency, req.TargetCurrency, req.Amount, req.Reference)
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.ConsumeExchangeRateLockResponse{
		RateDecimal:     lock.EffectiveRate,
		ConvertedAmount: lock.ConvertedMinor,
		SpreadCost:      lock.SpreadCost,
	}, nil
}

func (s *FxGrpcServer) SetExchangeRate(ctx context.Context, req *pb.SetExchangeRateRequest) (*pb.SetExchangeRateResponse, error) {
	updated, err := s.engine.SetRate(req.SourceCurrency, req.TargetCurrency, req.Rate, req.Source, req.ActorId)
	if err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[FX] rate set %s->%s = %s (source %s, by %q)", req.SourceCurrency, req.TargetCurrency, req.Rate, req.Source, req.ActorId)
	return &pb.SetExchangeRateResponse{UpdatedAt: updated.Unix()}, nil
}

func (s *FxGrpcServer) RemoveExchangeRateSource(ctx context.Context, req *pb.RemoveExchangeRateSourceRequest) (*pb.RemoveExchangeRateSourceResponse, error) {
	if err := s.engine.RemoveSource(req.SourceCurrency, req.TargetCurrency, req.Source); err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[FX] %s removed from %s->%s by %q", req.Source, req.SourceCurrency, req.TargetCurrency, req.ActorId)
	return &pb.RemoveExchangeRateSourceResponse{}, nil
}

func (s *FxGrpcServer) ListExchangeRates(ctx context.Context, _ *pb.ListExchangeRatesRequest) (*pb.ListExchangeRatesResponse, error) {
	rates, err := s.engine.ListRates()
	if err != nil {
		return nil, toStatus(err)
	}
	cfg := s.engine.Settings()
	out := &pb.ListExchangeRatesResponse{MaxRateAgeSeconds: int64(cfg.MaxRateAge.Seconds()),
		MinSources: int32(max(cfg.MinSources, 1)), OutlierBandBps: cfg.BandBps, Pivot: cfg.Pivot}
	for _, r := range rates {
		rate := &pb.ExchangeRate{
			SourceCurrency: r.Source, TargetCurrency: r.Target, Rate: r.Base,
			Source: r.From, UpdatedAt: r.UpdatedAt.UnixMilli(), Stale: r.Refusal != "", Reason: r.Refusal, UpdatedBy: r.UpdatedBy,
		}
		for _, x := range r.Readings {
			rate.Sources = append(rate.Sources, &pb.RateReading{
				Source: x.Source, Rate: engine.RateString(x.Rate), ObservedAt: x.ObservedAt.UnixMilli(), UpdatedBy: x.UpdatedBy, State: x.State,
			})
		}
		out.Rates = append(out.Rates, rate)
	}
	spreads, err := s.engine.ListSpreads()
	if err != nil {
		return nil, toStatus(err)
	}
	for i := range spreads {
		out.Spreads = append(out.Spreads, toPBSpread(&spreads[i]))
	}
	return out, nil
}

func toPBSpread(s *engine.Spread) *pb.CorridorSpread {
	return &pb.CorridorSpread{
		CorridorId: s.CorridorID, SourceCurrency: s.SourceCurrency, TargetCurrency: s.TargetCurrency, SpreadBps: s.SpreadBps,
		MinMargin: s.MinMargin, MaxMargin: s.MaxMargin, UpdatedBy: s.UpdatedBy, UpdatedAt: s.UpdatedAt.UnixMilli(),
	}
}

func (s *FxGrpcServer) SetCorridorSpread(ctx context.Context, req *pb.CorridorSpread) (*pb.CorridorSpread, error) {
	saved, err := s.engine.SetSpread(engine.Spread{
		CorridorID: req.CorridorId, SourceCurrency: req.SourceCurrency, TargetCurrency: req.TargetCurrency,
		SpreadBps: req.SpreadBps, MinMargin: req.MinMargin, MaxMargin: req.MaxMargin, UpdatedBy: req.UpdatedBy,
	})
	if err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[FX] spread of corridor %s set to %d bps (margin %d to %d) by %q", saved.CorridorID, saved.SpreadBps, saved.MinMargin, saved.MaxMargin, req.UpdatedBy)
	return toPBSpread(saved), nil
}

func (s *FxGrpcServer) ListFxPositions(ctx context.Context, req *pb.ListFxPositionsRequest) (*pb.ListFxPositionsResponse, error) {
	list, err := s.engine.ListPositions(ctx, req.Environment)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &pb.ListFxPositionsResponse{}
	for _, p := range list {
		out.Positions = append(out.Positions, &pb.FxPosition{Currency: p.Currency, Position: p.Position, Limit: p.Limit, State: p.State, UpdatedBy: p.UpdatedBy})
	}
	return out, nil
}

func (s *FxGrpcServer) SetPositionLimit(ctx context.Context, req *pb.SetPositionLimitRequest) (*pb.SetPositionLimitResponse, error) {
	if err := s.engine.SetPositionLimit(req.Environment, req.Currency, req.Limit, req.ActorId); err != nil {
		return nil, toStatus(err)
	}
	log.Printf("[FX] position limit of %s %s set to %d by %q", req.Environment, req.Currency, req.Limit, req.ActorId)
	return &pb.SetPositionLimitResponse{}, nil
}
