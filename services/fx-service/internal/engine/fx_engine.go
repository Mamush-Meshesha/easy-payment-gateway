// Package engine quotes and locks FX rates.
//
// Rates are data, not code: each source's rate for a pair is stored (admin entry
// or a configured feed, see package ingest), and the rate used is the median of
// the fresh sources that agree (see rates.go). All money math is exact
// (math/big), and a lock is persisted so it survives a restart.
package engine

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/fx-service/migrations"
	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-money"
)

var (
	ErrUnsupportedCurrencyPair = errors.New("unsupported currency pair")
	ErrRateStale               = errors.New("every source's rate is older than FX_MAX_RATE_AGE")
	ErrTooFewSources           = errors.New("too few fresh sources agree on the rate")
	ErrNoSpread                = errors.New("the corridor has no FX spread")
	ErrInvalidSpread           = errors.New("invalid FX spread")
	ErrAmountTooSmall          = errors.New("the amount is too small to convert")
	ErrInvalidRate             = errors.New("invalid exchange rate")
	ErrRateLockNotFound        = errors.New("rate lock not found or expired")
	ErrRateLockMismatch        = errors.New("rate lock does not match the transaction")
	ErrRateLockUsed            = errors.New("rate lock already funds another payment")
)

// LockedQuote is a rate guaranteed until ExpiresAt for one conversion.
type LockedQuote struct {
	LockID         string `gorm:"primaryKey"`
	SourceCurrency string `gorm:"size:3;not null"`
	TargetCurrency string `gorm:"size:3;not null"`
	BaseRate       string `gorm:"not null"`
	EffectiveRate  string `gorm:"not null"`
	CorridorID     string `gorm:"size:36;not null;default:''"`
	SpreadBps      int64  `gorm:"not null"`
	RateSource     string
	Pivot          string         `gorm:"size:3;not null;default:''"` // see Quote
	Official       []OfficialRate `gorm:"type:text;serializer:json"`  // what the quote had to show
	AmountMinor    int64          `gorm:"not null"`
	ConvertedMinor int64          `gorm:"not null"`
	SpreadCost     int64          `gorm:"not null;default:0"` // base-rate conversion minus ConvertedMinor (platform FX margin)
	ExpiresAt      time.Time      `gorm:"not null;index"`
	UsedBy         *string        `gorm:"size:64;index"` // the payment this lock funds; set once
	UsedAt         *time.Time
	CreatedAt      time.Time
}

func (LockedQuote) TableName() string { return "fx_rate_locks" }

// Quote is a current base rate.
type Quote struct {
	BaseRate  *big.Rat
	Source    string
	Pivot     string // set when no source gives the pair: the currency it was priced through
	UpdatedAt time.Time
}

type Config struct {
	MaxRateAge time.Duration // older rates are refused
	MinSources int           // fresh sources that must agree; less than 1 counts as 1
	BandBps    int64         // a source further than this from the median is left out; 0 = no limit
	Pivot      string        // pairs no source gives are priced through this currency; "" = never
	LockTTL    time.Duration // how long a locked rate is guaranteed
}

// ConfigFromEnv reads FX_MAX_RATE_AGE (default 72h: a weekend
// without markets), FX_LOCK_TTL (default 15m),
// FX_MIN_SOURCES (default 2), FX_OUTLIER_BAND_BPS (default 200) and FX_PIVOT
// (default USD, "none" to switch it off).
func ConfigFromEnv(get func(string) string) (Config, error) {
	var cfg Config
	var err error
	maxAge := 72 * time.Hour
	if v := strings.TrimSpace(get("FX_MAX_RATE_AGE")); v != "" {
		if maxAge, err = time.ParseDuration(v); err != nil || maxAge <= 0 {
			return cfg, fmt.Errorf("FX_MAX_RATE_AGE must be a positive duration (e.g. 72h), got %q", v)
		}
	}
	ttl := 15 * time.Minute
	if v := strings.TrimSpace(get("FX_LOCK_TTL")); v != "" {
		if ttl, err = time.ParseDuration(v); err != nil || ttl <= 0 {
			return cfg, fmt.Errorf("FX_LOCK_TTL must be a positive duration, got %q", v)
		}
	}
	minSources, band := int64(2), int64(200)
	for _, v := range []struct {
		key      string
		min, max int64
		to       *int64
	}{{"FX_MIN_SOURCES", 1, 20, &minSources}, {"FX_OUTLIER_BAND_BPS", 1, 9999, &band}} {
		raw := strings.TrimSpace(get(v.key))
		if raw == "" {
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < v.min || n > v.max {
			return cfg, fmt.Errorf("%s must be an integer from %d to %d, got %q", v.key, v.min, v.max, raw)
		}
		*v.to = n
	}
	pivot := strings.ToUpper(strings.TrimSpace(get("FX_PIVOT")))
	switch {
	case pivot == "":
		pivot = "USD"
	case pivot == "NONE":
		pivot = ""
	case !money.IsSupported(pivot):
		return cfg, fmt.Errorf("FX_PIVOT must be a currency or none, got %q", pivot)
	}
	return Config{MaxRateAge: maxAge, LockTTL: ttl, MinSources: int(minSources), BandBps: band, Pivot: pivot}, nil
}

type FXEngine struct {
	db        *gorm.DB
	cfg       Config
	now       func() time.Time
	positions Positions // nil: LIVE conversions are refused
}

func NewFXEngine(db *gorm.DB, cfg Config) *FXEngine {
	return &FXEngine{db: db, cfg: cfg, now: time.Now}
}

// SetClock replaces the clock (tests).
func (e *FXEngine) SetClock(now func() time.Time) { e.now = now }

// Migrate creates the tables. Rates from when a pair had only one row (fx_rates)
// become the reading of the source they name.
func Migrate(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return gomigrate.Apply(context.Background(), sqlDB, "fx-service", migrations.FS)
	}
	if err := db.AutoMigrate(&Reading{}, &Spread{}, &PositionLimit{}, &LockedQuote{}); err != nil {
		return err
	}
	if !db.Migrator().HasTable("fx_rates") {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO fx_rate_readings (pair, source, rate, observed_at, updated_by)
			SELECT pair, LOWER(TRIM(source)), rate, updated_at, COALESCE(updated_by, '') FROM fx_rates WHERE true ON CONFLICT DO NOTHING`).Error; err != nil {
			return err
		}
		return tx.Migrator().DropTable("fx_rates")
	})
}

func pairKey(src, tgt string) string { return src + "_" + tgt }

func normalizePair(src, tgt string) (string, string, error) {
	src, tgt = strings.ToUpper(strings.TrimSpace(src)), strings.ToUpper(strings.TrimSpace(tgt))
	if !money.IsSupported(src) || !money.IsSupported(tgt) {
		return "", "", ErrUnsupportedCurrencyPair
	}
	return src, tgt, nil
}

// Settings are the spread and maximum rate age in force.
func (e *FXEngine) Settings() Config { return e.cfg }

// GetRate returns the current base rate.
// It fails when too few fresh sources agree. Only a pair no source gives at all
// is priced through the pivot currency, from two rates that each pass the same
// rules: a pair whose own sources disagree stays refused.
func (e *FXEngine) GetRate(src, tgt string) (*Quote, error) {
	src, tgt, err := normalizePair(src, tgt)
	if err != nil {
		return nil, err
	}
	if src == tgt {
		one := big.NewRat(1, 1)
		return &Quote{BaseRate: one, Source: "identity", UpdatedAt: e.now()}, nil
	}

	q, err := e.direct(src, tgt)
	if pivot := e.cfg.Pivot; errors.Is(err, ErrUnsupportedCurrencyPair) && pivot != "" && src != pivot && tgt != pivot {
		return e.through(pivot, src, tgt)
	}
	return q, err
}

// direct is the rate the sources of the pair itself give.
func (e *FXEngine) direct(src, tgt string) (*Quote, error) {
	m, err := e.market(src, tgt)
	if err != nil {
		return nil, err
	}
	if m.refusal != nil {
		return nil, fmt.Errorf("%s_%s: %w", src, tgt, m.refusal)
	}
	return &Quote{BaseRate: m.base, Source: m.sources, UpdatedAt: m.asOf}, nil
}

// through prices src→tgt as src→pivot→tgt. It is as old as the older of the two.
func (e *FXEngine) through(pivot, src, tgt string) (*Quote, error) {
	in, err := e.direct(src, pivot)
	if err != nil {
		return nil, err
	}
	out, err := e.direct(pivot, tgt)
	if err != nil {
		return nil, err
	}
	q := &Quote{
		BaseRate: new(big.Rat).Mul(in.BaseRate, out.BaseRate), Pivot: pivot, UpdatedAt: in.UpdatedAt,
		Source: fmt.Sprintf("%s_%s: %s; %s_%s: %s", src, pivot, in.Source, pivot, tgt, out.Source),
	}
	if out.UpdatedAt.Before(q.UpdatedAt) {
		q.UpdatedAt = out.UpdatedAt
	}
	return q, nil
}

// Convert converts minor units of src into minor units of tgt at rate,
// accounting for each currency's decimals. Rounds down: never credit more
// than the rate covers.
func Convert(amountMinor int64, src, tgt string, rate *big.Rat) (int64, error) {
	expS, err := money.Exponent(src)
	if err != nil {
		return 0, err
	}
	expT, err := money.Exponent(tgt)
	if err != nil {
		return 0, err
	}
	v := new(big.Rat).Mul(big.NewRat(amountMinor, 1), rate)
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(expT-expS))), nil)
	if expT >= expS {
		v.Mul(v, new(big.Rat).SetInt(scale))
	} else {
		v.Quo(v, new(big.Rat).SetInt(scale))
	}
	q := new(big.Int).Quo(v.Num(), v.Denom()) // amounts are non-negative: truncation = floor
	if !q.IsInt64() {
		return 0, fmt.Errorf("converted amount overflows")
	}
	return q.Int64(), nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// ParseRate parses a stored decimal rate.
func ParseRate(s string) (*big.Rat, bool) { return new(big.Rat).SetString(s) }

// RateString renders a rate for APIs and storage (12 decimals, trailing zeros trimmed).
func RateString(r *big.Rat) string {
	s := r.FloatString(12)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// LockRequest is a conversion to price.
type LockRequest struct {
	CorridorID  string
	Environment string // whose positions count; anything but TEST is LIVE
	Source      string
	Target      string
	Amount      int64 // minor units of Source
	// TargetAmount, instead of Amount, is what the conversion must bring. The
	// amount is then the least that does, in whole units of Source: some wallets
	// take no cents.
	TargetAmount int64
	// Official names the official rates (Currency, Source) the quote must carry.
	Official []OfficialRate
}

// LockRate guarantees a conversion on a corridor for Config.LockTTL and persists
// it: the base rate less the corridor's margin. src→tgt is the corridor's
// direction, or the reverse for money that goes back. It is refused when it
// would take a currency further past its position limit.
func (e *FXEngine) LockRate(ctx context.Context, req LockRequest) (*LockedQuote, error) {
	corridorID, src, tgt, amountMinor := req.CorridorID, req.Source, req.Target, req.Amount
	if (amountMinor == 0) == (req.TargetAmount == 0) || amountMinor < 0 || req.TargetAmount < 0 {
		return nil, fmt.Errorf("%w: the amount must be positive", ErrAmountTooSmall)
	}
	src, tgt, err := normalizePair(src, tgt)
	if err != nil {
		return nil, err
	}
	spread, err := e.spreadOf(corridorID)
	if err != nil {
		return nil, err
	}
	q, err := e.GetRate(src, tgt)
	if err != nil {
		return nil, err
	}
	if req.TargetAmount > 0 {
		if amountMinor, err = spread.amountFor(req.TargetAmount, src, tgt, q.BaseRate); err != nil {
			return nil, err
		}
	}
	atBase, err := Convert(amountMinor, src, tgt, q.BaseRate)
	if err != nil {
		return nil, err
	}
	converted, effective, err := spread.apply(amountMinor, atBase, src, tgt, q.BaseRate)
	if err != nil {
		return nil, err
	}
	official := make([]OfficialRate, 0, len(req.Official))
	for _, o := range req.Official {
		rate, err := e.officialRate(src, tgt, o)
		if err != nil {
			return nil, err
		}
		o.Rate = RateString(rate)
		official = append(official, o)
	}
	if err := e.checkPositions(ctx, req.Environment, map[string]int64{src: amountMinor, tgt: -converted}); err != nil {
		return nil, err
	}

	lock := &LockedQuote{
		LockID:         "fxlock_" + uuid.NewString(),
		CorridorID:     corridorID,
		SourceCurrency: src,
		TargetCurrency: tgt,
		BaseRate:       RateString(q.BaseRate),
		EffectiveRate:  RateString(effective),
		SpreadBps:      spread.SpreadBps,
		RateSource:     q.Source,
		Pivot:          q.Pivot,
		Official:       official,
		AmountMinor:    amountMinor,
		ConvertedMinor: converted,
		SpreadCost:     atBase - converted,
		ExpiresAt:      e.now().Add(e.cfg.LockTTL).UTC(),
	}
	if err := e.db.Create(lock).Error; err != nil {
		return nil, err
	}
	return lock, nil
}

// VerifyLock confirms that a locked rate exists, is unexpired and matches the currencies.
func (e *FXEngine) VerifyLock(lockID, src, tgt string) (*LockedQuote, error) {
	var lock LockedQuote
	if err := e.db.Where("lock_id = ?", lockID).Take(&lock).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRateLockNotFound
		}
		return nil, err
	}
	if e.now().After(lock.ExpiresAt) {
		return nil, ErrRateLockNotFound
	}
	if lock.SourceCurrency != strings.ToUpper(src) || lock.TargetCurrency != strings.ToUpper(tgt) {
		return nil, ErrRateLockMismatch
	}
	return &lock, nil
}

// ConsumeLock binds an unexpired lock to one payment (reference). The update is
// conditional (used_by IS NULL), so two payments can never consume the same
// lock. Repeating it for the same reference returns the lock (retries are safe).
// Once bound, the rate holds for that payment even after the lock's expiry.
func (e *FXEngine) ConsumeLock(lockID, corridorID, src, tgt string, amountMinor int64, reference string) (*LockedQuote, error) {
	if reference == "" {
		return nil, fmt.Errorf("%w: reference required", ErrRateLockMismatch)
	}
	var lock LockedQuote
	if err := e.db.Where("lock_id = ?", lockID).Take(&lock).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRateLockNotFound
		}
		return nil, err
	}
	if lock.SourceCurrency != strings.ToUpper(src) || lock.TargetCurrency != strings.ToUpper(tgt) || lock.AmountMinor != amountMinor || lock.CorridorID != corridorID {
		return nil, ErrRateLockMismatch
	}
	if lock.UsedBy != nil {
		if *lock.UsedBy == reference {
			return &lock, nil
		}
		return nil, ErrRateLockUsed
	}
	now := e.now().UTC()
	res := e.db.Model(&LockedQuote{}).
		Where("lock_id = ? AND used_by IS NULL AND expires_at > ?", lockID, now).
		Updates(map[string]interface{}{"used_by": reference, "used_at": now})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 1 {
		lock.UsedBy, lock.UsedAt = &reference, &now
		return &lock, nil
	}
	// Lost a race, or expired: re-read to tell which.
	if err := e.db.Where("lock_id = ?", lockID).Take(&lock).Error; err != nil {
		return nil, err
	}
	if lock.UsedBy != nil && *lock.UsedBy == reference {
		return &lock, nil
	}
	if lock.UsedBy != nil {
		return nil, ErrRateLockUsed
	}
	return nil, ErrRateLockNotFound // expired
}
