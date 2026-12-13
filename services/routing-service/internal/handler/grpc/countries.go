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

func countryStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrInvalidCountry):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, engine.ErrCountryNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrCountryNotReady):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, engine.ErrCountryChanged):
		return status.Error(codes.Aborted, err.Error())
	}
	return status.Error(codes.Internal, "country store error")
}

func toPBCountry(c *engine.Country) *pb.Country {
	var holidays []*pb.Holiday
	for _, h := range c.Holidays {
		holidays = append(holidays, &pb.Holiday{Date: h.Date, Name: h.Name})
	}
	return &pb.Country{
		Iso2: c.ISO2, Iso3: c.ISO3, Name: c.Name, PhoneCode: c.PhoneCode, Timezone: c.Timezone,
		Status: c.Status, Currencies: c.Currencies, Languages: c.Languages, Regulator: c.Regulator,
		PapssStatus: c.PapssStatus, FxRegime: c.FxRegime, OfficialRateSource: c.OfficialRateSource, FxNotes: c.FxNotes, RepatriationRules: c.RepatriationRules,
		LicenceRoute: c.LicenceRoute, Licensee: c.Licensee, DataResidency: c.DataResidency,
		BusinessDays: c.BusinessDays, Holidays: holidays,
		Version: c.Version, UpdatedBy: c.UpdatedBy, UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func (s *RoutingGrpcServer) ListCountries(ctx context.Context, _ *pb.ListCountriesRequest) (*pb.ListCountriesResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	list, err := st.ListCountries()
	if err != nil {
		return nil, countryStatus(err)
	}
	out := &pb.ListCountriesResponse{}
	for i := range list {
		out.Countries = append(out.Countries, toPBCountry(&list[i]))
	}
	return out, nil
}

func (s *RoutingGrpcServer) UpdateCountry(ctx context.Context, req *pb.UpdateCountryRequest) (*pb.Country, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	in := req.GetCountry()
	var holidays []engine.Holiday
	for _, h := range in.GetHolidays() {
		holidays = append(holidays, engine.Holiday{Date: h.GetDate(), Name: h.GetName()})
	}
	c, err := st.UpdateCountry(engine.Country{
		ISO2: in.GetIso2(), Status: in.GetStatus(), Currencies: in.GetCurrencies(), Languages: in.GetLanguages(),
		Regulator: in.GetRegulator(), PapssStatus: in.GetPapssStatus(), FxRegime: in.GetFxRegime(), OfficialRateSource: in.GetOfficialRateSource(),
		FxNotes: in.GetFxNotes(), RepatriationRules: in.GetRepatriationRules(),
		LicenceRoute: in.GetLicenceRoute(), Licensee: in.GetLicensee(), DataResidency: in.GetDataResidency(),
		BusinessDays: in.GetBusinessDays(), Holidays: holidays,
		Version: in.GetVersion(),
	}, req.ActorId, req.Reason)
	if err != nil {
		return nil, countryStatus(err)
	}
	return toPBCountry(c), nil
}

func (s *RoutingGrpcServer) ListCountryChanges(ctx context.Context, req *pb.ListCountryChangesRequest) (*pb.ListCountryChangesResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	list, err := st.ListCountryChanges(req.Iso2, int(req.Limit))
	if err != nil {
		return nil, countryStatus(err)
	}
	out := &pb.ListCountryChangesResponse{}
	for i := range list {
		c := &list[i]
		out.Changes = append(out.Changes, &pb.CountryChange{
			Id: c.ID.String(), Iso2: c.ISO2, Before: toPBCountry(&c.Before), After: toPBCountry(&c.After),
			ActorId: c.ActorID, Reason: c.Reason, ChangedAt: c.ChangedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}
