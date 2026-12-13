package grpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"gorm.io/gorm"

	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

func setRails(t *testing.T, db *gorm.DB, code, currency string, change func(*engine.Scheme), rails ...engine.SchemeRail) {
	t.Helper()
	var sc engine.Scheme
	require.NoError(t, db.Where("code = ? AND currency = ?", code, currency).Take(&sc).Error)
	sc.Rails = rails
	if change != nil {
		change(&sc)
	}
	require.NoError(t, db.Save(&sc).Error)
}

func codesOf(r *pb.ResolveRailsResponse) (out []string) {
	for _, c := range r.GetRails() {
		out = append(out, c.Rail)
	}
	return out
}

func TestResolveRails(t *testing.T) {
	s, _, db := corridorServerDB(t)
	now := time.Now()
	both := []string{"COLLECT", "PAYOUT"}
	rail := func(code string, certified, enabled bool, caps ...string) engine.SchemeRail {
		r := engine.SchemeRail{Rail: code, Capabilities: caps, Enabled: enabled}
		if certified {
			r.CertifiedAt = &now
		}
		return r
	}
	setRails(t, db, "mtn_momo_gh", "GHS", func(sc *engine.Scheme) { sc.MinAmount, sc.MaxAmount = 100, 5000 },
		rail("direct", false, true, both...), rail("aggro", true, true, both...), rail("other", true, true, "COLLECT"), rail("off", true, false, both...))
	setRails(t, db, "telecel_cash_gh", "GHS", nil, rail("aggro", true, true, both...))
	setRails(t, db, "at_money_gh", "GHS", nil, rail("off", true, false, both...))
	setRails(t, db, "mtn_momo_ug", "UGX", func(sc *engine.Scheme) { sc.Enabled = false }, rail("aggro", true, true, both...))

	base := pb.ResolveRailsRequest{Method: "MTN_MoMo_GH", Country: "gh", Currency: "ghs", Direction: "COLLECT", Amount: 1000, Environment: "LIVE"}
	for name, c := range map[string]struct {
		change func(*pb.ResolveRailsRequest)
		rails  []string
		code   codes.Code
	}{
		"LIVE: certified and on, catalog order": {rails: []string{"aggro", "other"}},
		"LIVE payout":                           {change: func(r *pb.ResolveRailsRequest) { r.Direction = "PAYOUT" }, rails: []string{"aggro"}},
		"TEST: certificate not needed":          {change: func(r *pb.ResolveRailsRequest) { r.Environment = "TEST" }, rails: []string{"direct", "aggro", "other"}},
		"unknown environment is LIVE":           {change: func(r *pb.ResolveRailsRequest) { r.Environment = "" }, rails: []string{"aggro", "other"}},
		"by a provider of one scheme":           {change: func(r *pb.ResolveRailsRequest) { r.Method = "other" }, rails: []string{"aggro", "other"}},
		"a provider of several schemes":         {change: func(r *pb.ResolveRailsRequest) { r.Method = "aggro" }, code: codes.NotFound},
		"too little":                            {change: func(r *pb.ResolveRailsRequest) { r.Amount = 99 }, code: codes.OutOfRange},
		"too much":                              {change: func(r *pb.ResolveRailsRequest) { r.Amount = 5001 }, code: codes.OutOfRange},
		"another country":                       {change: func(r *pb.ResolveRailsRequest) { r.Country = "KE" }, code: codes.NotFound},
		"every rail off":                        {change: func(r *pb.ResolveRailsRequest) { r.Method = "at_money_gh" }, code: codes.FailedPrecondition},
		"scheme off":                            {change: func(r *pb.ResolveRailsRequest) { r.Method, r.Country, r.Currency = "mtn_momo_ug", "", "UGX" }, code: codes.FailedPrecondition},
		"LIVE without a certified rail":         {change: func(r *pb.ResolveRailsRequest) { r.Method, r.Country, r.Currency = "telebirr_et", "", "ETB" }, code: codes.NotFound},
		"LIVE without any rail":                 {change: func(r *pb.ResolveRailsRequest) { r.Method, r.Country, r.Currency = "mpesa_ke", "", "KES" }, code: codes.NotFound},
		"TEST without any rail: the hub": {change: func(r *pb.ResolveRailsRequest) {
			r.Method, r.Country, r.Currency, r.Environment = "mpesa_ke", "", "KES", "TEST"
		}, rails: []string{"sandbox_hub"}},
		"bad direction": {change: func(r *pb.ResolveRailsRequest) { r.Direction = "REFUND" }, code: codes.InvalidArgument},
		"no amount":     {change: func(r *pb.ResolveRailsRequest) { r.Amount = 0 }, code: codes.InvalidArgument},
	} {
		req := &pb.ResolveRailsRequest{Method: base.Method, Country: base.Country, Currency: base.Currency, Direction: base.Direction, Amount: base.Amount, Environment: base.Environment}
		if c.change != nil {
			c.change(req)
		}
		res, err := s.ResolveRails(context.Background(), req)
		assert.Equal(t, c.code, code(err), name)
		assert.Equal(t, c.rails, codesOf(res), name)
	}
}

// An unhealthy rail goes last, is never dropped, and recovers with time. LIVE
// and TEST, and collecting and paying out, are judged apart.
func TestResolveRails_Health(t *testing.T) {
	s, st, db := corridorServerDB(t)
	clock := time.Now()
	st.SetClock(func() time.Time { return clock })
	certified := func(code string) engine.SchemeRail {
		return engine.SchemeRail{Rail: code, Capabilities: []string{"COLLECT", "PAYOUT"}, Enabled: true, CertifiedAt: &clock}
	}
	setRails(t, db, "mtn_momo_gh", "GHS", nil, certified("a"), certified("b"))
	order := func(direction, environment string) []string {
		t.Helper()
		res, err := s.ResolveRails(context.Background(), &pb.ResolveRailsRequest{Method: "mtn_momo_gh", Currency: "GHS", Direction: direction, Amount: 1000, Environment: environment})
		require.NoError(t, err)
		return codesOf(res)
	}
	report := func(rail string, n int, ok bool, ms int64) {
		t.Helper()
		for range n {
			_, err := s.RecordRailResult(context.Background(), &pb.RecordRailResultRequest{Rail: rail, Direction: "COLLECT", Environment: "LIVE", Ok: ok, LatencyMs: ms})
			require.NoError(t, err)
		}
	}
	report("a", 9, false, 10)
	assert.Equal(t, []string{"a", "b"}, order("COLLECT", "LIVE"), "too few calls to judge")
	report("a", 1, false, 10)
	assert.Equal(t, []string{"b", "a"}, order("COLLECT", "LIVE"))
	assert.Equal(t, []string{"a", "b"}, order("PAYOUT", "LIVE"))
	assert.Equal(t, []string{"a", "b"}, order("COLLECT", "TEST"))

	report("b", 10, true, 60000)
	assert.Equal(t, []string{"a", "b"}, order("COLLECT", "LIVE"), "both unhealthy: catalog order")

	clock = clock.Add(time.Hour)
	report("b", 10, true, 60000)
	assert.Equal(t, []string{"a", "b"}, order("COLLECT", "LIVE"), "a recovered, b is slow")

	_, err := s.RecordRailResult(context.Background(), &pb.RecordRailResultRequest{Rail: "A B", Direction: "COLLECT"})
	assert.Equal(t, codes.InvalidArgument, code(err))
}
