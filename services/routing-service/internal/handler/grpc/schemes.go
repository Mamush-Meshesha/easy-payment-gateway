package grpc

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

func schemeStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrInvalidScheme):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrSchemeNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrSchemeChanged), errors.Is(err, engine.ErrSchemeExists):
		return status.Error(codes.Aborted, err.Error())
	}
	return status.Error(codes.Internal, "scheme store error")
}

func toPBScheme(c *engine.Scheme) *pb.Scheme {
	if c == nil {
		return nil
	}
	out := &pb.Scheme{
		Code: c.Code, Currency: c.Currency, Country: c.Country, Type: c.Type, Name: c.Name, Capabilities: c.Capabilities,
		MinAmount: c.MinAmount, MaxAmount: c.MaxAmount, CutOff: c.CutOff, DisputeResponseDays: c.DisputeResponseDays, Enabled: c.Enabled,
		Version: c.Version, UpdatedBy: c.UpdatedBy, UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
	}
	for _, r := range c.Rails {
		rail := &pb.SchemeRail{Rail: r.Rail, Capabilities: r.Capabilities, Enabled: r.Enabled}
		if r.CertifiedAt != nil {
			rail.CertifiedAt = r.CertifiedAt.UTC().Format(time.RFC3339)
		}
		out.Rails = append(out.Rails, rail)
	}
	return out
}

func (s *RoutingGrpcServer) ListSchemes(ctx context.Context, req *pb.ListSchemesRequest) (*pb.ListSchemesResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	list, err := st.ListSchemes(req.Country)
	if err != nil {
		return nil, schemeStatus(err)
	}
	out := &pb.ListSchemesResponse{}
	for i := range list {
		out.Schemes = append(out.Schemes, toPBScheme(&list[i]))
	}
	return out, nil
}

func (s *RoutingGrpcServer) SaveScheme(ctx context.Context, req *pb.SaveSchemeRequest) (*pb.Scheme, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	in := req.GetScheme()
	sc := engine.Scheme{
		Code: in.GetCode(), Currency: in.GetCurrency(), Country: in.GetCountry(), Type: in.GetType(), Name: in.GetName(),
		Capabilities: in.GetCapabilities(), MinAmount: in.GetMinAmount(), MaxAmount: in.GetMaxAmount(),
		CutOff: in.GetCutOff(), DisputeResponseDays: in.GetDisputeResponseDays(), Enabled: in.GetEnabled(), Version: in.GetVersion(),
	}
	for _, r := range in.GetRails() {
		sc.Rails = append(sc.Rails, engine.SchemeRail{Rail: r.GetRail(), Capabilities: r.GetCapabilities(), Enabled: r.GetEnabled()})
	}
	saved, err := st.SaveScheme(sc, req.ActorId, req.Reason)
	if err != nil {
		return nil, schemeStatus(err)
	}
	return toPBScheme(saved), nil
}

func (s *RoutingGrpcServer) RecordConformance(ctx context.Context, req *pb.RecordConformanceRequest) (*pb.Scheme, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	saved, err := st.RecordConformance(req.Code, req.Currency, req.Rail, req.Capabilities, req.ActorId, req.Reason)
	if err != nil {
		return nil, schemeStatus(err)
	}
	return toPBScheme(saved), nil
}

func (s *RoutingGrpcServer) ListSchemeChanges(ctx context.Context, req *pb.ListSchemeChangesRequest) (*pb.ListSchemeChangesResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	list, err := st.ListSchemeChanges(req.Code, int(req.Limit))
	if err != nil {
		return nil, schemeStatus(err)
	}
	out := &pb.ListSchemeChangesResponse{}
	for i := range list {
		c := &list[i]
		out.Changes = append(out.Changes, &pb.SchemeChange{
			Id: c.ID.String(), Before: toPBScheme(c.Before), After: toPBScheme(&c.After),
			ActorId: c.ActorID, Reason: c.Reason, ChangedAt: c.ChangedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}
