package grpc_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"

	"payment-gateway/routing-service/internal/engine"
	routing_grpc "payment-gateway/routing-service/internal/handler/grpc"
	pb "payment-gateway/routing-service/proto"
)

// certify puts a certified rail on a scheme, as the conformance kit will.
func certify(t *testing.T, db *gorm.DB, schemeCode, currency, rail string, caps ...string) {
	t.Helper()
	var sc engine.Scheme
	require.NoError(t, db.Where("code = ? AND currency = ?", schemeCode, currency).Take(&sc).Error)
	now := time.Now()
	sc.Rails = []engine.SchemeRail{{Rail: rail, Capabilities: caps, Enabled: true, CertifiedAt: &now}}
	require.NoError(t, db.Save(&sc).Error)
}

func scheme(t *testing.T, s *routing_grpc.RoutingGrpcServer, code string) *pb.Scheme {
	t.Helper()
	list, err := s.ListSchemes(context.Background(), &pb.ListSchemesRequest{})
	require.NoError(t, err)
	i := slices.IndexFunc(list.Schemes, func(c *pb.Scheme) bool { return c.Code == code })
	require.GreaterOrEqual(t, i, 0, code)
	return list.Schemes[i]
}

func save(s *routing_grpc.RoutingGrpcServer, c *pb.Scheme) (*pb.Scheme, error) {
	return s.SaveScheme(context.Background(), &pb.SaveSchemeRequest{Scheme: c, ActorId: "admin-1", Reason: "test change"})
}

// LIVE payments need the merchant's tier; TEST payments do not.
func TestCorridor_KycTier(t *testing.T) {
	s, _, db := corridorServerDB(t)
	ctx := context.Background()
	merchant := uuid.NewString()
	for _, iso := range []string{"KE", "ET"} {
		_, err := change(t, s, iso, reviewed)
		require.NoError(t, err)
	}
	certify(t, db, "mpesa_ke", "KES", "mpesa", "COLLECT")
	certify(t, db, "telebirr_et", "ETB", "telebirr", "PAYOUT")
	in := clone(keToEt)
	in.MinKycTier = 4
	_, err := s.UpsertCorridor(ctx, in)
	assert.Equal(t, codes.InvalidArgument, code(err))
	in.MinKycTier = 2
	c, err := s.UpsertCorridor(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, int32(2), c.MinKycTier)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)

	pay := func(env string, tier int32) codes.Code {
		_, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{MerchantId: merchant, PayerCountry: "KE", SourceCurrency: "KES",
			SettlementCurrency: "ETB", Amount: 5000, PaymentId: uuid.NewString(), Environment: env, KycTier: tier})
		return code(err)
	}
	assert.Equal(t, codes.OK, pay("TEST", 0))
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE", 1))
	assert.Equal(t, codes.OK, pay("LIVE", 2))

	in.MinKycTier = 0
	c, err = s.UpsertCorridor(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, int32(1), c.MinKycTier, "any verified merchant")
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE", 0), "not verified")
}

// Every seeded row must pass the checks an admin's change goes through, every
// country must be reachable, and every wallet go-msisdn suggests must exist.
func TestSchemeSeed(t *testing.T) {
	s, _ := corridorServer(t)
	list, err := s.ListSchemes(context.Background(), &pb.ListSchemesRequest{})
	require.NoError(t, err)
	countries, known := map[string]bool{}, map[string]bool{}
	for _, c := range list.Schemes {
		countries[c.Country], known[c.Code] = true, true
		for _, r := range c.Rails {
			assert.Empty(t, r.CertifiedAt, "%s: nothing is certified from the seed", c.Code)
		}
		_, err := save(s, c)
		assert.NoError(t, err, "%s %s", c.Code, c.Currency)
	}
	assert.Len(t, countries, 54)

	raw, err := os.ReadFile("../../../../../packages/go-msisdn/rules.json")
	require.NoError(t, err)
	var rules map[string]struct{ Wallets map[string][]string }
	require.NoError(t, json.Unmarshal(raw, &rules))
	for _, r := range rules {
		for code := range r.Wallets {
			assert.True(t, known[code], "go-msisdn suggests %s, which is not in the catalog", code)
		}
	}
}

func TestScheme_CreateChangeAndHistory(t *testing.T) {
	s, _ := corridorServer(t)
	ctx := context.Background()
	c, err := save(s, &pb.Scheme{Code: "airtel_money_gh", Currency: "ghs", Country: "gh", Type: "MOBILE_MONEY", Name: "Airtel Money",
		Capabilities: []string{"collect"}, Enabled: true, Rails: []*pb.SchemeRail{
			{Rail: "hub_b", Capabilities: []string{"COLLECT"}, Enabled: true, CertifiedAt: "2026-01-01T00:00:00Z"},
			{Rail: "hub_a", Capabilities: []string{"COLLECT"}, Enabled: true},
		}})
	require.NoError(t, err)
	assert.Equal(t, int64(1), c.Version)
	assert.Equal(t, "GHS", c.Currency)
	assert.Equal(t, "hub_b", c.Rails[0].Rail, "the order is the priority")
	assert.Empty(t, c.Rails[0].CertifiedAt, "an admin cannot certify a rail")

	again := proto.Clone(c).(*pb.Scheme)
	again.Version = 0
	_, err = save(s, again)
	assert.Equal(t, codes.Aborted, code(err), "it already exists")

	c.MaxAmount, c.Type = 500000, "BANK"
	changed, err := save(s, c)
	require.NoError(t, err)
	assert.Equal(t, "MOBILE_MONEY", changed.Type, "the type is fixed")
	_, err = save(s, c)
	assert.Equal(t, codes.Aborted, code(err), "an old version")

	h, err := s.ListSchemeChanges(ctx, &pb.ListSchemeChangesRequest{Code: "airtel_money_gh"})
	require.NoError(t, err)
	require.Len(t, h.Changes, 2)
	assert.Equal(t, int64(500000), h.Changes[0].After.MaxAmount)
	assert.Equal(t, int64(0), h.Changes[0].Before.MaxAmount)
	assert.Nil(t, h.Changes[1].Before, "created")
	assert.Equal(t, "admin-1", h.Changes[1].ActorId)
}

func TestScheme_RefusesBadInput(t *testing.T) {
	s, _ := corridorServer(t)
	for name, mut := range map[string]func(*pb.Scheme){
		"currency of another country": func(c *pb.Scheme) { c.Currency, c.Version = "KES", 0 },
		"code of another country":     func(c *pb.Scheme) { c.Code, c.Version = "telebirr_ke", 0 },
		"unknown country":             func(c *pb.Scheme) { c.Code, c.Country, c.Version = "telebirr_xx", "XX", 0 },
		"unknown type":                func(c *pb.Scheme) { c.Code, c.Type, c.Version = "new_et", "CASH", 0 },
		"no name":                     func(c *pb.Scheme) { c.Name = " " },
		"unknown capability":          func(c *pb.Scheme) { c.Capabilities = append(c.Capabilities, "FLY") },
		"no capability":               func(c *pb.Scheme) { c.Capabilities = nil },
		"rail beyond the scheme":      func(c *pb.Scheme) { c.Rails[0].Capabilities = []string{"NAME_CHECK"} },
		"rail without capability":     func(c *pb.Scheme) { c.Rails[0].Capabilities = nil },
		"rail twice":                  func(c *pb.Scheme) { c.Rails = append(c.Rails, c.Rails[0]) },
		"limits swapped":              func(c *pb.Scheme) { c.MinAmount, c.MaxAmount = 10, 5 },
		"cut-off":                     func(c *pb.Scheme) { c.CutOff = "25:00" },
	} {
		c := scheme(t, s, "telebirr_et")
		mut(c)
		_, err := save(s, c)
		assert.Equal(t, codes.InvalidArgument, code(err), name)
	}
	_, err := save(s, &pb.Scheme{Code: "nothing_et", Currency: "ETB", Version: 3})
	assert.Equal(t, codes.NotFound, code(err))
	_, err = s.SaveScheme(context.Background(), &pb.SaveSchemeRequest{Scheme: scheme(t, s, "telebirr_et"), ActorId: "admin-1"})
	assert.Equal(t, codes.InvalidArgument, code(err), "no reason")
}

// A certificate survives unrelated changes and is lost when the rail is given
// something it was not tested for, or is removed and added again.
func TestScheme_Certificate(t *testing.T) {
	s, _, db := corridorServerDB(t)
	certify(t, db, "telebirr_et", "ETB", "telebirr", "COLLECT", "REFUND")
	edit := func(mut func(*pb.Scheme)) *pb.Scheme {
		c := scheme(t, s, "telebirr_et")
		mut(c)
		out, err := save(s, c)
		require.NoError(t, err)
		return out
	}
	assert.NotEmpty(t, edit(func(c *pb.Scheme) { c.MaxAmount = 100 }).Rails[0].CertifiedAt)
	assert.NotEmpty(t, edit(func(c *pb.Scheme) { c.Rails[0].Capabilities = []string{"COLLECT"} }).Rails[0].CertifiedAt)
	assert.Empty(t, edit(func(c *pb.Scheme) { c.Rails[0].Capabilities = []string{"COLLECT", "PAYOUT"} }).Rails[0].CertifiedAt)

	certify(t, db, "telebirr_et", "ETB", "telebirr", "COLLECT")
	rail := edit(func(c *pb.Scheme) { c.Rails = nil })
	assert.Empty(t, rail.Rails)
	assert.Empty(t, edit(func(c *pb.Scheme) {
		c.Rails = []*pb.SchemeRail{{Rail: "telebirr", Capabilities: []string{"COLLECT"}, Enabled: true}}
	}).Rails[0].CertifiedAt)
}

// Only a run that proves everything the rail does certifies it; a later run
// that does not takes the certificate away.
func TestScheme_RecordConformance(t *testing.T) {
	s, _, db := corridorServerDB(t)
	ctx := context.Background()
	record := func(rail string, caps ...string) (*pb.Scheme, error) {
		return s.RecordConformance(ctx, &pb.RecordConformanceRequest{Code: "telebirr_et", Currency: "etb", Rail: rail, Capabilities: caps, ActorId: "admin-1", Reason: "kit run"})
	}
	seeded := scheme(t, s, "telebirr_et").Version

	c, err := record("telebirr", "COLLECT") // the rail also refunds
	require.NoError(t, err)
	assert.Empty(t, c.Rails[0].CertifiedAt)
	assert.Equal(t, seeded, c.Version, "nothing changed, so nothing is recorded")

	c, err = record("telebirr", "COLLECT", "REFUND", "QUERY")
	require.NoError(t, err)
	assert.NotEmpty(t, c.Rails[0].CertifiedAt)

	c, err = record("telebirr")
	require.NoError(t, err)
	assert.Empty(t, c.Rails[0].CertifiedAt)

	hist, err := s.ListSchemeChanges(ctx, &pb.ListSchemeChangesRequest{Code: "telebirr_et"})
	require.NoError(t, err)
	require.Len(t, hist.Changes, 2)
	assert.NotEmpty(t, hist.Changes[0].Before.Rails[0].CertifiedAt, "the audit log keeps the state before")
	assert.Empty(t, hist.Changes[0].After.Rails[0].CertifiedAt)

	_, err = record("mpesa", "COLLECT")
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "not a rail of the scheme")
	certify(t, db, "telebirr_et", "ETB", "sandbox_et", "COLLECT")
	_, err = record("sandbox_et", "COLLECT")
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "a sandbox is never certified")
}
