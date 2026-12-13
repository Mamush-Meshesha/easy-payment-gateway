package grpc

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

func corridorStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrNoCorridor):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrMerchantNotEnabled):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, engine.ErrCorridorDisabled), errors.Is(err, engine.ErrAmbiguousCorridor),
		errors.Is(err, engine.ErrCountryNotOpen), errors.Is(err, engine.ErrCountryCurrency), errors.Is(err, engine.ErrRailNotCertified),
		errors.Is(err, engine.ErrKycTier), errors.Is(err, engine.ErrRouteApproval):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, engine.ErrAmountOutOfRange), errors.Is(err, engine.ErrDailyLimitReached):
		return status.Error(codes.OutOfRange, err.Error())
	case errors.Is(err, engine.ErrInvalidCorridor):
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, "corridor store error")
}

func toPBCorridor(c *engine.Corridor) *pb.Corridor {
	return &pb.Corridor{
		Id: c.ID.String(), SrcCountry: c.SrcCountry, DstCountry: c.DstCountry,
		SrcCurrency: c.SrcCurrency, DstCurrency: c.DstCurrency,
		CollectProvider: c.CollectProvider, PayoutProvider: c.PayoutProvider,
		Enabled: c.Enabled, MinKycTier: c.MinKycTier, MinAmount: c.MinAmount, MaxAmount: c.MaxAmount,
		DailyLimit: c.DailyLimit, NettingEnabled: c.NettingEnabled, UsedToday: c.UsedToday,
		CollectTimeoutMin: c.CollectTimeoutMin, PayoutTimeoutMin: c.PayoutTimeoutMin, PayoutRetries: c.PayoutRetries, ReturnAfterMin: c.ReturnAfterMin,
		FxApprovalRef: c.FxApprovalRef, FxApprovedUntil: c.FxApprovedUntil,
	}
}

func (s *RoutingGrpcServer) store() (*engine.CorridorStore, error) {
	if s.corridors == nil {
		return nil, status.Error(codes.Unavailable, "corridors are not configured")
	}
	return s.corridors, nil
}

func (s *RoutingGrpcServer) ResolveCorridor(ctx context.Context, req *pb.ResolveCorridorRequest) (*pb.ResolveCorridorResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "merchant_id must be a UUID")
	}
	c, err := st.Resolve(engine.ResolveRequest{
		MerchantID: merchantID, PayerCountry: req.PayerCountry,
		SourceCurrency: req.SourceCurrency, SettlementCurrency: req.SettlementCurrency,
		Amount: req.Amount, PaymentID: req.PaymentId, Environment: req.Environment, KycTier: req.KycTier, CheckOnly: req.CheckOnly,
	})
	if err != nil {
		return nil, corridorStatus(err)
	}
	official, err := st.OfficialRates(*c)
	if err != nil {
		return nil, corridorStatus(err)
	}
	out := &pb.ResolveCorridorResponse{Corridor: toPBCorridor(c)}
	for _, o := range official {
		out.OfficialRates = append(out.OfficialRates, &pb.OfficialRateSource{Currency: o.Currency, Source: o.Source})
	}
	return out, nil
}

func (s *RoutingGrpcServer) ListPayerOptions(ctx context.Context, req *pb.ListPayerOptionsRequest) (*pb.ListPayerOptionsResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "merchant_id must be a UUID")
	}
	list, err := st.PayerOptions(merchantID, req.HomeCountry, req.Currency, req.Environment, req.KycTier)
	if err != nil {
		return nil, corridorStatus(err)
	}
	out := &pb.ListPayerOptionsResponse{}
	for _, o := range list {
		row := &pb.PayerOption{Country: o.Country.ISO2, CountryName: o.Country.Name, Currency: o.Currency, Languages: o.Country.Languages}
		if o.CorridorID != uuid.Nil {
			row.CorridorId = o.CorridorID.String()
		}
		for _, m := range o.Methods {
			row.Methods = append(row.Methods, &pb.PayerMethod{Code: m.Code, Name: m.Name, Type: m.Type, Rails: m.Rails})
		}
		out.Options = append(out.Options, row)
	}
	return out, nil
}

func (s *RoutingGrpcServer) UpsertCorridor(ctx context.Context, req *pb.Corridor) (*pb.Corridor, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	c, err := st.Upsert(engine.Corridor{
		SrcCountry: req.SrcCountry, DstCountry: req.DstCountry,
		SrcCurrency: req.SrcCurrency, DstCurrency: req.DstCurrency,
		CollectProvider: req.CollectProvider, PayoutProvider: req.PayoutProvider,
		Enabled: req.Enabled, MinKycTier: req.MinKycTier, MinAmount: req.MinAmount, MaxAmount: req.MaxAmount,
		DailyLimit: req.DailyLimit, NettingEnabled: req.NettingEnabled,
		CollectTimeoutMin: req.CollectTimeoutMin, PayoutTimeoutMin: req.PayoutTimeoutMin, PayoutRetries: req.PayoutRetries, ReturnAfterMin: req.ReturnAfterMin,
		FxApprovalRef: req.FxApprovalRef, FxApprovedUntil: req.FxApprovedUntil,
	})
	if err != nil {
		return nil, corridorStatus(err)
	}
	return toPBCorridor(c), nil
}

func (s *RoutingGrpcServer) ListCorridors(ctx context.Context, req *pb.ListCorridorsRequest) (*pb.ListCorridorsResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	var merchant *uuid.UUID
	if req.MerchantId != "" {
		id, err := uuid.Parse(req.MerchantId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "merchant_id must be a UUID")
		}
		merchant = &id
	}
	list, err := st.List(merchant)
	if err != nil {
		return nil, corridorStatus(err)
	}
	out := &pb.ListCorridorsResponse{}
	for i := range list {
		out.Corridors = append(out.Corridors, toPBCorridor(&list[i]))
	}
	return out, nil
}

func (s *RoutingGrpcServer) SetMerchantCorridor(ctx context.Context, req *pb.SetMerchantCorridorRequest) (*pb.SetMerchantCorridorResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	merchantID, err1 := uuid.Parse(req.MerchantId)
	corridorID, err2 := uuid.Parse(req.CorridorId)
	if err1 != nil || err2 != nil {
		return nil, status.Error(codes.InvalidArgument, "merchant_id and corridor_id must be UUIDs")
	}
	if err := st.SetMerchant(merchantID, corridorID, req.Enabled); err != nil {
		return nil, corridorStatus(err)
	}
	return &pb.SetMerchantCorridorResponse{}, nil
}
