// Package engine screens payers and merchants, watches payments, and keeps the
// cases people decide on.
package engine

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	pii "payment-gateway/go-pii"
)

type Config struct {
	RefreshEvery  time.Duration // how often a list is read again
	ApplyEvery    time.Duration
	AlertScore    int // from this score a case is opened
	HoldScore     int // from this score the payment waits for the decision
	RetentionDays int // where a country has no rule of its own
	// StoredIn are the countries whose rules allow personal data to be kept
	// where this deployment keeps it.
	StoredIn []string
}

// ConfigFromEnv reads COMPLIANCE_REFRESH_EVERY (24h), COMPLIANCE_APPLY_EVERY (10s),
// COMPLIANCE_ALERT_SCORE (50), COMPLIANCE_HOLD_SCORE (100),
// COMPLIANCE_RETENTION_DAYS (1825) and DATA_STORED_IN (e.g. "ET,KE").
func ConfigFromEnv(get func(string) string) (Config, error) {
	cfg := Config{RefreshEvery: 24 * time.Hour, ApplyEvery: 10 * time.Second, AlertScore: 50, HoldScore: 100, RetentionDays: 5 * 365}
	for key, to := range map[string]*time.Duration{"COMPLIANCE_REFRESH_EVERY": &cfg.RefreshEvery, "COMPLIANCE_APPLY_EVERY": &cfg.ApplyEvery} {
		if v := get(key); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return cfg, fmt.Errorf("%s must be a duration above zero", key)
			}
			*to = d
		}
	}
	for key, to := range map[string]*int{"COMPLIANCE_ALERT_SCORE": &cfg.AlertScore, "COMPLIANCE_HOLD_SCORE": &cfg.HoldScore, "COMPLIANCE_RETENTION_DAYS": &cfg.RetentionDays} {
		if v := get(key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 {
				return cfg, fmt.Errorf("%s must be a whole number above zero", key)
			}
			*to = n
		}
	}
	for _, c := range strings.Split(get("DATA_STORED_IN"), ",") {
		if c = strings.ToUpper(strings.TrimSpace(c)); c != "" {
			cfg.StoredIn = append(cfg.StoredIn, c)
		}
	}
	return cfg, nil
}

// Merchant is who is paid.
type Merchant struct {
	ID             string
	LegalName      string
	DisplayName    string
	Country        string
	Tier           int
	Representative Person
}

type Merchants interface {
	Get(ctx context.Context, id string) (*Merchant, error)
	// Each calls fn with every merchant that is not suspended.
	Each(ctx context.Context, fn func(*Merchant) error) error
	// Account is where the merchant is paid in a currency; "" when it has none.
	Account(ctx context.Context, id, currency string) (string, error)
	Suspend(ctx context.Context, id, reason string) error
}

type Payments interface {
	// Resolve lets a held payment go on, or refuses it.
	Resolve(ctx context.Context, id uuid.UUID, release bool) error
	Statuses(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

type Countries interface {
	// Residency is the country's rule on where personal data may be kept.
	Residency(ctx context.Context, country string) (string, error)
}

// Fetcher reads a published list.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (io.ReadCloser, error)
}

type Engine struct {
	db        *gorm.DB
	cfg       Config
	box       *pii.Box
	merchants Merchants
	payments  Payments
	countries Countries
	fetcher   Fetcher
	now       func() time.Time

	book      atomic.Pointer[book]
	refreshMu sync.Mutex
}

func New(db *gorm.DB, cfg Config, box *pii.Box, m Merchants, p Payments, c Countries, f Fetcher) *Engine {
	return &Engine{db: db, cfg: cfg, box: box, merchants: m, payments: p, countries: c, fetcher: f, now: time.Now}
}

func validEnvironment(env string) error {
	if env != Live && env != Test {
		return fmt.Errorf("%w: the environment is TEST or LIVE", ErrInvalid)
	}
	return nil
}

func code(v string, length int) bool {
	return len(v) == length && strings.ToUpper(v) == v && !strings.ContainsFunc(v, func(r rune) bool { return r < 'A' || r > 'Z' })
}

func oneOf(v string, all ...string) bool { return slices.Contains(all, v) }
