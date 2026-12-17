package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/liquidity-service/migrations"
)

type Config struct {
	CoverEvery    time.Duration // how often waiting payments are covered
	BalanceEvery  time.Duration // how often partners are asked for their balance
	NetEvery      time.Duration // the netting cycle
	MaxBalanceAge time.Duration // an older balance pays nothing
	SendEvery     time.Duration // how often the banks' files are exchanged
	AnswerWithin  time.Duration // a sent instruction without an end after this needs a person
}

// ConfigFromEnv reads LIQUIDITY_COVER_EVERY (default 15s), LIQUIDITY_BALANCE_EVERY
// (1m), LIQUIDITY_NET_EVERY (1h), LIQUIDITY_MAX_BALANCE_AGE (24h),
// SETTLEMENT_SEND_EVERY (1m) and SETTLEMENT_ANSWER_WITHIN (24h).
func ConfigFromEnv(get func(string) string) (Config, error) {
	cfg := Config{
		CoverEvery: 15 * time.Second, BalanceEvery: time.Minute, NetEvery: time.Hour, MaxBalanceAge: 24 * time.Hour,
		SendEvery: time.Minute, AnswerWithin: 24 * time.Hour,
	}
	for key, to := range map[string]*time.Duration{
		"LIQUIDITY_COVER_EVERY": &cfg.CoverEvery, "LIQUIDITY_BALANCE_EVERY": &cfg.BalanceEvery,
		"LIQUIDITY_NET_EVERY": &cfg.NetEvery, "LIQUIDITY_MAX_BALANCE_AGE": &cfg.MaxBalanceAge,
		"SETTLEMENT_SEND_EVERY": &cfg.SendEvery, "SETTLEMENT_ANSWER_WITHIN": &cfg.AnswerWithin,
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
	banks    map[string]map[string]Bank // environment → route
	now      func() time.Time
	low      map[string]bool // pools whose alert was given; only the balance worker uses it
	late     map[string]bool // instructions whose alert was given; only the bank worker uses it
}

func New(db *gorm.DB, cfg Config, payments Payments, network Network, partners Partners, ledger Ledger) *Engine {
	return &Engine{db: db, cfg: cfg, payments: payments, network: network, partners: partners, ledger: ledger, now: time.Now,
		banks: map[string]map[string]Bank{}, low: map[string]bool{}, late: map[string]bool{}}
}

// SetBank connects the bank of a route. A route without one is not used.
func (e *Engine) SetBank(environment, route string, b Bank) {
	if e.banks[environment] == nil {
		e.banks[environment] = map[string]Bank{}
	}
	e.banks[environment][route] = b
}

// SetClock replaces the clock (tests).
func (e *Engine) SetClock(now func() time.Time) { e.now = now }

func Migrate(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return gomigrate.Apply(context.Background(), sqlDB, "liquidity-service", migrations.FS)
	}
	return db.AutoMigrate(&Pool{}, &Payment{}, &Instruction{}, &BankAccount{}, &Message{})
}
