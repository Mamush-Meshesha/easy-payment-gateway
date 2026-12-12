package engine

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Config struct {
	CoverEvery    time.Duration // how often waiting payments are covered
	BalanceEvery  time.Duration // how often partners are asked for their balance
	NetEvery      time.Duration // the netting cycle
	MaxBalanceAge time.Duration // an older balance pays nothing
	// The banks that execute instructions; empty = that route is not set up.
	PapssBank         string
	CorrespondentBank string
}

// ConfigFromEnv reads LIQUIDITY_COVER_EVERY (default 15s), LIQUIDITY_BALANCE_EVERY
// (1m), LIQUIDITY_NET_EVERY (1h), LIQUIDITY_MAX_BALANCE_AGE (24h),
// SETTLEMENT_PAPSS_BANK and SETTLEMENT_CORRESPONDENT_BANK.
func ConfigFromEnv(get func(string) string) (Config, error) {
	cfg := Config{
		CoverEvery: 15 * time.Second, BalanceEvery: time.Minute, NetEvery: time.Hour, MaxBalanceAge: 24 * time.Hour,
		PapssBank: strings.TrimSpace(get("SETTLEMENT_PAPSS_BANK")), CorrespondentBank: strings.TrimSpace(get("SETTLEMENT_CORRESPONDENT_BANK")),
	}
	for key, to := range map[string]*time.Duration{
		"LIQUIDITY_COVER_EVERY": &cfg.CoverEvery, "LIQUIDITY_BALANCE_EVERY": &cfg.BalanceEvery,
		"LIQUIDITY_NET_EVERY": &cfg.NetEvery, "LIQUIDITY_MAX_BALANCE_AGE": &cfg.MaxBalanceAge,
	} {
		v := strings.TrimSpace(get(key))
		if v == "" {
			continue
		}
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Second {
			return cfg, fmt.Errorf("%s must be a duration of at least 1s (e.g. 1m), got %q", key, v)
		}
		*to = d
	}
	return cfg, nil
}

type Engine struct {
	db       *gorm.DB
	cfg      Config
	payments Payments
	network  Network
	partners Partners
	ledger   Ledger
	now      func() time.Time
	low      map[string]bool // pools whose alert was given; only the balance worker uses it
}

func New(db *gorm.DB, cfg Config, payments Payments, network Network, partners Partners, ledger Ledger) *Engine {
	return &Engine{db: db, cfg: cfg, payments: payments, network: network, partners: partners, ledger: ledger, now: time.Now, low: map[string]bool{}}
}

// SetClock replaces the clock (tests).
func (e *Engine) SetClock(now func() time.Time) { e.now = now }

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(&Pool{}, &Payment{}, &Instruction{})
}
