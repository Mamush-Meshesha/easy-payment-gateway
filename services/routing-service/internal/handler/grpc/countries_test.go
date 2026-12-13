package grpc_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"payment-gateway/go-money"
	"payment-gateway/go-msisdn"
	"payment-gateway/routing-service/internal/engine"
	routing_grpc "payment-gateway/routing-service/internal/handler/grpc"
	pb "payment-gateway/routing-service/proto"
)

func country(t *testing.T, s *routing_grpc.RoutingGrpcServer, iso2 string) *pb.Country {
	t.Helper()
	list, err := s.ListCountries(context.Background(), &pb.ListCountriesRequest{})
	require.NoError(t, err)
	for _, c := range list.Countries {
		if c.Iso2 == iso2 {
			return c
		}
	}
	t.Fatalf("country %s not found", iso2)
	return nil
}

// change applies mut to the current row and saves it.
func change(t *testing.T, s *routing_grpc.RoutingGrpcServer, iso2 string, mut func(*pb.Country)) (*pb.Country, error) {
	t.Helper()
	c := country(t, s, iso2)
	mut(c)
	return s.UpdateCountry(context.Background(), &pb.UpdateCountryRequest{Country: c, ActorId: "admin-1", Reason: "test change"})
}

func reviewed(c *pb.Country) {
	c.Status, c.FxRegime, c.LicenceRoute, c.Licensee, c.DataResidency = "LIVE", "MANAGED", "PARTNER", "Partner Bank", "NONE"
	c.Holidays = []*pb.Holiday{{Date: "2099-12-25", Name: "Christmas Day"}}
}

func TestCountrySeed_54CompleteRows(t *testing.T) {
	seed, err := engine.SeedCountries()
	require.NoError(t, err)
	require.Len(t, seed, 54)
	iso2, iso3, phone := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range seed {
		assert.Regexp(t, `^[A-Z]{2}$`, c.ISO2)
		assert.Regexp(t, `^[A-Z]{3}$`, c.ISO3)
		assert.Regexp(t, `^[1-9][0-9]{1,2}$`, c.PhoneCode, c.Name)
		assert.Equal(t, msisdn.CallingCode(c.ISO2), c.PhoneCode, "%s: go-msisdn has another calling code", c.Name)
		assert.False(t, iso2[c.ISO2] || iso3[c.ISO3] || phone[c.PhoneCode], "duplicate code: %s", c.Name)
		iso2[c.ISO2], iso3[c.ISO3], phone[c.PhoneCode] = true, true, true
		_, err := time.LoadLocation(c.Timezone)
		assert.NoError(t, err, c.Name)
		assert.Len(t, c.BusinessDays, 5, c.Name)
		assert.NotEmpty(t, c.Regulator, c.Name)
		assert.NotEmpty(t, c.Languages, c.Name)
		require.NotEmpty(t, c.Currencies, c.Name)
		for _, cur := range c.Currencies {
			assert.True(t, money.IsSupported(cur), "%s: go-money does not know %s", c.Name, cur)
		}
		assert.NotEqual(t, engine.CountryLive, c.Status, "%s: nothing goes live from the seed", c.Name)
	}
}

// merchant-service verifies businesses in the countries of this registry.
func TestCountrySeed_MatchesKybRules(t *testing.T) {
	raw, err := os.ReadFile("../../../../merchant-service/src/config/kyc-requirements.json")
	require.NoError(t, err)
	var kyb struct {
		Countries map[string]struct{ Alpha3, Name string }
	}
	require.NoError(t, json.Unmarshal(raw, &kyb))
	seed, err := engine.SeedCountries()
	require.NoError(t, err)
	assert.Len(t, kyb.Countries, len(seed))
	for _, c := range seed {
		assert.Equal(t, c.ISO3, kyb.Countries[c.ISO2].Alpha3, c.Name)
		assert.Equal(t, c.Name, kyb.Countries[c.ISO2].Name)
	}
}

func TestCountry_RestartKeepsAdminChanges(t *testing.T) {
	s, _, db := corridorServerDB(t)
	_, err := change(t, s, "KE", func(c *pb.Country) { c.Status = "DISABLED" })
	require.NoError(t, err)
	require.NoError(t, engine.MigrateCountries(db))
	assert.Equal(t, "DISABLED", country(t, s, "KE").Status)
}

// Enabling a country for TEST is a data change only, and takes effect at once.
func TestCountry_StatusGatesCorridorsAndPayments(t *testing.T) {
	s, _, db := corridorServerDB(t)
	ctx := context.Background()
	merchant := uuid.NewString()
	zmToEt := &pb.Corridor{SrcCountry: "ZM", DstCountry: "ET", SrcCurrency: "ZMW", DstCurrency: "ETB",
		CollectProvider: "sandbox_zm", PayoutProvider: "telebirr", Enabled: true}

	_, err := s.UpsertCorridor(ctx, clone(zmToEt))
	assert.Equal(t, codes.FailedPrecondition, code(err), "Zambia starts disabled")
	off := clone(zmToEt)
	off.Enabled = false
	_, err = s.UpsertCorridor(ctx, off)
	require.NoError(t, err, "a disabled corridor can always be saved")

	_, err = change(t, s, "ZM", func(c *pb.Country) { c.Status = "TEST_ONLY" })
	require.NoError(t, err)
	c, err := s.UpsertCorridor(ctx, clone(zmToEt))
	require.NoError(t, err)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)

	pay := func(env string) codes.Code {
		_, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{MerchantId: merchant, PayerCountry: "ZM", SourceCurrency: "ZMW",
			SettlementCurrency: "ETB", Amount: 5000, PaymentId: uuid.NewString(), Environment: env, KycTier: 1})
		return code(err)
	}
	assert.Equal(t, codes.OK, pay("TEST"))
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE"))
	assert.Equal(t, codes.FailedPrecondition, pay(""), "no environment is treated as LIVE")

	_, err = change(t, s, "ZM", reviewed)
	require.NoError(t, err)
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE"), "the merchant's country is still TEST_ONLY")
	_, err = change(t, s, "ET", reviewed)
	require.NoError(t, err)
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE"), "no rail is certified")
	certify(t, db, "mtn_momo_zm", "ZMW", "sandbox_zm", "COLLECT")
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE"), "the payout rail is not certified")
	certify(t, db, "telebirr_et", "ETB", "telebirr", "PAYOUT")
	assert.Equal(t, codes.OK, pay("LIVE"))
	assert.Equal(t, codes.OK, pay("TEST"))

	_, err = change(t, s, "ET", func(c *pb.Country) { c.Status = "DISABLED" })
	require.NoError(t, err)
	assert.Equal(t, codes.FailedPrecondition, pay("TEST"), "switching a country off stops payments at once")
}

func TestCorridor_CurrencyMustBeAcceptedInTheCountry(t *testing.T) {
	s, _ := corridorServer(t)
	c := clone(keToEt)
	c.DstCurrency = "USD"
	_, err := s.UpsertCorridor(context.Background(), c)
	assert.Equal(t, codes.FailedPrecondition, code(err))
	_, err = change(t, s, "ET", func(c *pb.Country) { c.Currencies = []string{"ETB", "usd"} })
	require.NoError(t, err)
	_, err = s.UpsertCorridor(context.Background(), clone(c))
	assert.NoError(t, err)
}

func TestCountry_LiveNeedsReview(t *testing.T) {
	s, _ := corridorServer(t)
	for name, mut := range map[string]func(*pb.Country){
		"FX regime":       func(c *pb.Country) { c.FxRegime = "UNKNOWN" },
		"licence route":   func(c *pb.Country) { c.LicenceRoute = "UNKNOWN" },
		"licensee":        func(c *pb.Country) { c.Licensee = " " },
		"data residency":  func(c *pb.Country) { c.DataResidency = "UNKNOWN" },
		"coming holidays": func(c *pb.Country) { c.Holidays[0].Date = "2020-12-25" },
		"XXX":             func(c *pb.Country) { c.Currencies = []string{"XXX"} },
	} {
		_, err := change(t, s, "KE", func(c *pb.Country) { reviewed(c); mut(c) })
		assert.Equal(t, codes.FailedPrecondition, code(err), name)
		assert.ErrorContains(t, err, name)
	}
	assert.Equal(t, "TEST_ONLY", country(t, s, "KE").Status)
}

func TestCountry_KeepsItsBankCalendar(t *testing.T) {
	s, _ := corridorServer(t)
	assert.Equal(t, []string{"SUN", "MON", "TUE", "WED", "THU"}, country(t, s, "EG").BusinessDays)
	_, err := change(t, s, "KE", func(c *pb.Country) {
		c.BusinessDays = []string{"sat", "MON", "mon"}
		c.Holidays = []*pb.Holiday{{Date: "2026-12-25", Name: "Christmas Day "}, {Date: "2026-12-12", Name: "Jamhuri Day"}}
	})
	require.NoError(t, err)
	c := country(t, s, "KE")
	assert.Equal(t, []string{"MON", "SAT"}, c.BusinessDays)
	require.Len(t, c.Holidays, 2)
	assert.Equal(t, []string{"2026-12-12", "Christmas Day"}, []string{c.Holidays[0].Date, c.Holidays[1].Name})
}

func TestCountry_UpdateValidatesAndAudits(t *testing.T) {
	s, _ := corridorServer(t)
	ctx := context.Background()
	before := country(t, s, "KE")

	for name, mut := range map[string]func(*pb.UpdateCountryRequest){
		"no admin":     func(r *pb.UpdateCountryRequest) { r.ActorId = " " },
		"short reason": func(r *pb.UpdateCountryRequest) { r.Reason = "x" },
		"bad status":   func(r *pb.UpdateCountryRequest) { r.Country.Status = "ON" },
		"bad regime":   func(r *pb.UpdateCountryRequest) { r.Country.FxRegime = "" },
		"no currency":  func(r *pb.UpdateCountryRequest) { r.Country.Currencies = nil },
		"no days":      func(r *pb.UpdateCountryRequest) { r.Country.BusinessDays = nil },
		"bad day":      func(r *pb.UpdateCountryRequest) { r.Country.BusinessDays = []string{"MONDAY"} },
		"bad holiday":  func(r *pb.UpdateCountryRequest) { r.Country.Holidays = []*pb.Holiday{{Date: "25/12/2026", Name: "x"}} },
		"no name":      func(r *pb.UpdateCountryRequest) { r.Country.Holidays = []*pb.Holiday{{Date: "2026-12-25"}} },
		"twice": func(r *pb.UpdateCountryRequest) {
			r.Country.Holidays = []*pb.Holiday{{Date: "2026-12-25", Name: "x"}, {Date: "2026-12-25", Name: "y"}}
		},
		"bad language": func(r *pb.UpdateCountryRequest) { r.Country.Languages = []string{"English"} },
	} {
		req := &pb.UpdateCountryRequest{Country: proto.Clone(before).(*pb.Country), ActorId: "admin-1", Reason: "valid reason"}
		mut(req)
		_, err := s.UpdateCountry(ctx, req)
		assert.Equal(t, codes.InvalidArgument, code(err), name)
	}
	_, err := s.UpdateCountry(ctx, &pb.UpdateCountryRequest{Country: &pb.Country{Iso2: "XX"}, ActorId: "a", Reason: "valid reason"})
	assert.Equal(t, codes.NotFound, code(err))

	in := proto.Clone(before).(*pb.Country)
	in.Status, in.Name, in.PhoneCode = "DISABLED", "Renamed", "999"
	got, err := s.UpdateCountry(ctx, &pb.UpdateCountryRequest{Country: in, ActorId: "admin-1", Reason: "regulator notice"})
	require.NoError(t, err)
	assert.Equal(t, before.Name, got.Name, "facts are fixed")
	assert.Equal(t, before.PhoneCode, got.PhoneCode)
	assert.Equal(t, before.Version+1, got.Version)

	// A form opened before that change must not switch the country back on.
	_, err = s.UpdateCountry(ctx, &pb.UpdateCountryRequest{Country: before, ActorId: "admin-2", Reason: "stale form"})
	assert.Equal(t, codes.Aborted, code(err))

	log, err := s.ListCountryChanges(ctx, &pb.ListCountryChangesRequest{Iso2: "ke"})
	require.NoError(t, err)
	require.Len(t, log.Changes, 1, "refused changes are not recorded")
	e := log.Changes[0]
	assert.Equal(t, []string{"TEST_ONLY", "DISABLED", "admin-1", "regulator notice"}, []string{e.Before.Status, e.After.Status, e.ActorId, e.Reason})
}
