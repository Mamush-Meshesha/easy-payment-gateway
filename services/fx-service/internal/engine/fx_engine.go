package engine

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrUnsupportedCurrencyPair = errors.New("unsupported currency pair")
	ErrRateLockNotFound        = errors.New("rate lock not found or expired")
	ErrRateLockMismatch        = errors.New("rate lock does not match transaction currencies")
)

type LockedQuote struct {
	LockID         string
	SourceCurrency string
	TargetCurrency string
	BaseRate       float64
	EffectiveRate  float64
	SpreadPercent  float64
	AmountMinor    int64
	ConvertedMinor int64
	ExpiresAt      time.Time
}

type FXEngine struct {
	mu            sync.RWMutex
	baseRates     map[string]float64
	locks         map[string]*LockedQuote
	defaultSpread float64 // e.g. 0.018 for 1.8% platform markup
}

func NewFXEngine() *FXEngine {
	e := &FXEngine{
		baseRates:     make(map[string]float64),
		locks:         make(map[string]*LockedQuote),
		defaultSpread: 0.018, // 1.8%
	}
	e.seedBaseRates()
	return e
}

func (e *FXEngine) seedBaseRates() {
	// Floating rate benchmarks post-reform
	e.baseRates["USD_ETB"] = 124.50
	e.baseRates["EUR_ETB"] = 134.20
	e.baseRates["GBP_ETB"] = 158.80
	e.baseRates["USD_EUR"] = 0.928
	e.baseRates["EUR_USD"] = 1.078
	e.baseRates["GBP_USD"] = 1.275
	e.baseRates["USD_KES"] = 130.20
	e.baseRates["KES_ETB"] = 0.95
}

func pairKey(src, tgt string) string {
	return fmt.Sprintf("%s_%s", strings.ToUpper(src), strings.ToUpper(tgt))
}

// GetRate retrieves the effective exchange rate with spread applied
func (e *FXEngine) GetRate(src, tgt string) (effectiveRate, baseRate float64, err error) {
	src = strings.ToUpper(src)
	tgt = strings.ToUpper(tgt)
	if src == tgt {
		return 1.0, 1.0, nil
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	key := pairKey(src, tgt)
	if rate, exists := e.baseRates[key]; exists {
		// Effective rate incorporates spread
		effective := rate * (1.0 - e.defaultSpread)
		return effective, rate, nil
	}

	// Check inverted pair
	invKey := pairKey(tgt, src)
	if invRate, exists := e.baseRates[invKey]; exists && invRate > 0 {
		base := 1.0 / invRate
		effective := base * (1.0 - e.defaultSpread)
		return effective, base, nil
	}

	return 0, 0, ErrUnsupportedCurrencyPair
}

// LockRate guarantees an exchange rate for 15 minutes
func (e *FXEngine) LockRate(src, tgt string, amountMinor int64) (*LockedQuote, error) {
	effective, base, err := e.GetRate(src, tgt)
	if err != nil {
		return nil, err
	}

	lockID := fmt.Sprintf("fxlock_%s", uuid.New().String()[:12])
	expiresAt := time.Now().Add(15 * time.Minute)

	convertedMinor := int64(math.Round(float64(amountMinor) * effective))

	quote := &LockedQuote{
		LockID:         lockID,
		SourceCurrency: strings.ToUpper(src),
		TargetCurrency: strings.ToUpper(tgt),
		BaseRate:       base,
		EffectiveRate:  effective,
		SpreadPercent:  e.defaultSpread * 100,
		AmountMinor:    amountMinor,
		ConvertedMinor: convertedMinor,
		ExpiresAt:      expiresAt,
	}

	e.mu.Lock()
	e.locks[lockID] = quote
	e.mu.Unlock()

	return quote, nil
}

// VerifyLock confirms that a locked rate exists and is still valid
func (e *FXEngine) VerifyLock(lockID, src, tgt string) (*LockedQuote, error) {
	e.mu.RLock()
	quote, exists := e.locks[lockID]
	e.mu.RUnlock()

	if !exists {
		return nil, ErrRateLockNotFound
	}

	if time.Now().After(quote.ExpiresAt) {
		return nil, ErrRateLockNotFound
	}

	if quote.SourceCurrency != strings.ToUpper(src) || quote.TargetCurrency != strings.ToUpper(tgt) {
		return nil, ErrRateLockMismatch
	}

	return quote, nil
}

// UpdateRate dynamically updates a currency pair rate (e.g. from live market feed)
func (e *FXEngine) UpdateRate(src, tgt string, rate float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.baseRates[pairKey(src, tgt)] = rate
}
