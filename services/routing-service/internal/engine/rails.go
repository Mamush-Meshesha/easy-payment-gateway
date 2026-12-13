package engine

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrNoRail         = errors.New("no usable rail for this method")
	ErrSchemeDisabled = errors.New("the method is switched off")
	ErrInvalidRail    = errors.New("invalid rail request")
)

// sandboxHub plays any scheme in TEST (provider-service).
const sandboxHub = sandboxPrefix + "hub"

// RailRequest asks for the rails that can move one amount.
type RailRequest struct {
	Method      string // a scheme code (mtn_momo_gh), or a rail's provider code when it names one scheme
	ProviderID  string // or the provider's ID; used when Method is not a scheme code
	Country     string // of the payer or payee; optional
	Currency    string
	Direction   string // CapCollect or CapPayout
	Amount      int64
	Environment string // TEST or LIVE; anything else is treated as LIVE
}

// RailChoice is one rail to try.
type RailChoice struct {
	Rail    string
	Healthy bool
}

func providerID(code string) string {
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte("provider."+lower(code))).String()
}

// ResolveRails returns the scheme and its rails in the order to try them: the
// catalog's order, with unhealthy rails last. An unhealthy rail is never left
// out, because it may be the only one and recovers only by being used. LIVE
// needs a certified rail. In TEST a scheme without a rail goes to the sandbox hub.
func (s *CorridorStore) ResolveRails(req RailRequest) (string, []RailChoice, error) {
	test := req.Environment == environmentTest
	if (req.Direction != CapCollect && req.Direction != CapPayout) || req.Amount <= 0 {
		return "", nil, fmt.Errorf("%w: a direction and a positive amount are required", ErrInvalidRail)
	}
	sc, err := s.schemeOf(req)
	if err != nil {
		return "", nil, err
	}
	switch {
	case !sc.Enabled:
		return "", nil, fmt.Errorf("%w: %s", ErrSchemeDisabled, sc.Code)
	case !slices.Contains(sc.Capabilities, req.Direction):
		return "", nil, fmt.Errorf("%w: %s does not offer %s", ErrNoRail, sc.Code, req.Direction)
	case req.Amount < sc.MinAmount || (sc.MaxAmount > 0 && req.Amount > sc.MaxAmount):
		return "", nil, fmt.Errorf("%w: %s takes %d to %d", ErrAmountOutOfRange, sc.Code, sc.MinAmount, sc.MaxAmount)
	}

	var out []RailChoice
	capable, enabled := 0, 0
	for _, r := range sc.Rails {
		if !slices.Contains(r.Capabilities, req.Direction) {
			continue
		}
		capable++
		if !r.Enabled {
			continue
		}
		enabled++
		if !test && r.CertifiedAt == nil {
			continue
		}
		healthy, err := s.railHealthy(r.Rail, req.Direction, environmentOf(test))
		if err != nil {
			return "", nil, err
		}
		out = append(out, RailChoice{Rail: r.Rail, Healthy: healthy})
	}
	switch {
	case len(out) > 0:
	case capable == 0 && test:
		out = []RailChoice{{Rail: sandboxHub, Healthy: true}}
	case capable > 0 && enabled == 0:
		return "", nil, fmt.Errorf("%w: every rail of %s is off", ErrSchemeDisabled, sc.Code)
	default:
		return "", nil, fmt.Errorf("%w: %s has no certified rail for %s", ErrNoRail, sc.Code, req.Direction)
	}
	slices.SortStableFunc(out, func(a, b RailChoice) int { return cmp.Compare(rank(a), rank(b)) })
	return sc.Code, out, nil
}

func rank(r RailChoice) int {
	if r.Healthy {
		return 0
	}
	return 1
}

func environmentOf(test bool) string {
	if test {
		return environmentTest
	}
	return "LIVE"
}

// schemeOf finds the scheme by its code, else the only one the named provider serves.
func (s *CorridorStore) schemeOf(req RailRequest) (*Scheme, error) {
	q := s.db.Where("currency = ?", upper(req.Currency)).Order("code")
	if c := upper(req.Country); c != "" {
		q = q.Where("country = ?", c)
	}
	var list []Scheme
	if err := q.Find(&list).Error; err != nil {
		return nil, err
	}
	method := lower(req.Method)
	if i := slices.IndexFunc(list, func(sc Scheme) bool { return sc.Code == method }); i >= 0 {
		return &list[i], nil
	}
	id := lower(req.ProviderID)
	if id == "" {
		id = providerID(method)
	}
	list = slices.DeleteFunc(list, func(sc Scheme) bool {
		return !slices.ContainsFunc(sc.Rails, func(r SchemeRail) bool { return providerID(r.Rail) == id })
	})
	if len(list) != 1 {
		return nil, fmt.Errorf("%w: %q names %d schemes in %s", ErrNoRail, req.Method, len(list), upper(req.Currency))
	}
	return &list[0], nil
}

// DisputeRules returns the scheme a payment was collected through. A scheme that
// is switched off keeps its rules: its earlier payments can still be disputed.
func (s *CorridorStore) DisputeRules(method, provider, country, currency string) (*Scheme, error) {
	return s.schemeOf(RailRequest{Method: method, ProviderID: provider, Country: country, Currency: currency})
}

// RailHealth counts one rail's answers in one minute. Only the rail's own
// failures count: a refusal because of the payee does not.
type RailHealth struct {
	Rail        string    `gorm:"size:50;primaryKey"`
	Direction   string    `gorm:"size:10;primaryKey"`
	Environment string    `gorm:"size:10;primaryKey"`
	Minute      time.Time `gorm:"primaryKey"`
	Calls       int64     `gorm:"not null"`
	Failures    int64     `gorm:"not null"`
	LatencyMs   int64     `gorm:"not null"` // total
}

// railHealthKept is how long counts are kept, for looking back at an incident.
const railHealthKept = 7 * 24 * time.Hour

// HealthPolicy says when a rail is unhealthy.
type HealthPolicy struct {
	Window       time.Duration // how far back to look
	MinCalls     int64         // fewer calls than this prove nothing: healthy
	MinSuccess   int64         // percent of calls answered
	MaxLatencyMs int64         // average
}

// HealthPolicyFromEnv reads the RAIL_HEALTH_* settings; unset ones keep the default.
func HealthPolicyFromEnv() HealthPolicy {
	num := func(key string, def int64) int64 {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			return def
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			log.Fatalf("%s must be a positive number", key)
		}
		return n
	}
	return HealthPolicy{
		Window:       time.Duration(num("RAIL_HEALTH_WINDOW_MINUTES", 15)) * time.Minute,
		MinCalls:     num("RAIL_HEALTH_MIN_CALLS", 10),
		MinSuccess:   num("RAIL_HEALTH_MIN_SUCCESS_PERCENT", 70),
		MaxLatencyMs: num("RAIL_HEALTH_MAX_LATENCY_MS", 4000),
	}
}

// RailResult is one answer of a rail, reported by the service that called it.
type RailResult struct {
	Rail, Direction, Environment string
	OK                           bool
	Latency                      time.Duration
}

func (s *CorridorStore) RecordRailResult(r RailResult) error {
	r.Rail = lower(r.Rail)
	if len(r.Rail) > maxSchemeCode || !schemeCodeRe.MatchString(r.Rail) || (r.Direction != CapCollect && r.Direction != CapPayout) || r.Latency < 0 {
		return fmt.Errorf("%w: a rail, a direction and a latency are required", ErrInvalidRail)
	}
	row := RailHealth{
		Rail: r.Rail, Direction: r.Direction, Environment: environmentOf(r.Environment == environmentTest),
		Minute: s.now().UTC().Truncate(time.Minute), Calls: 1, LatencyMs: r.Latency.Milliseconds(),
	}
	if !r.OK {
		row.Failures = 1
	}
	if err := s.db.Where("rail = ? AND minute < ?", r.Rail, row.Minute.Add(-railHealthKept)).Delete(&RailHealth{}).Error; err != nil {
		return err
	}
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "rail"}, {Name: "direction"}, {Name: "environment"}, {Name: "minute"}},
		DoUpdates: clause.Assignments(map[string]any{
			"calls":      gorm.Expr("rail_healths.calls + 1"),
			"failures":   gorm.Expr("rail_healths.failures + ?", row.Failures),
			"latency_ms": gorm.Expr("rail_healths.latency_ms + ?", row.LatencyMs),
		}),
	}).Create(&row).Error
}

func (s *CorridorStore) railHealthy(rail, direction, environment string) (bool, error) {
	var sum struct{ Calls, Failures, LatencyMs int64 }
	err := s.db.Model(&RailHealth{}).
		Select("COALESCE(SUM(calls), 0) AS calls, COALESCE(SUM(failures), 0) AS failures, COALESCE(SUM(latency_ms), 0) AS latency_ms").
		Where("rail = ? AND direction = ? AND environment = ? AND minute > ?", rail, direction, environment, s.now().UTC().Add(-s.health.Window)).
		Scan(&sum).Error
	if err != nil || sum.Calls < s.health.MinCalls || sum.Calls == 0 {
		return true, err
	}
	return (sum.Calls-sum.Failures)*100 >= s.health.MinSuccess*sum.Calls && sum.LatencyMs <= s.health.MaxLatencyMs*sum.Calls, nil
}
