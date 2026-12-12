package engine

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Reading is the last rate one source gave for a pair: 1 unit of the pair's
// source currency = Rate target units, at mid-market.
type Reading struct {
	Pair       string    `gorm:"primaryKey;size:7"`  // "USD_ETB"
	Source     string    `gorm:"primaryKey;size:64"` // lower case, e.g. "nbe-indicative"
	Rate       string    `gorm:"not null"`           // decimal string, never float
	ObservedAt time.Time `gorm:"not null"`           // when the source published it
	UpdatedBy  string    `gorm:"size:64;not null"`   // admin user id; empty for a feed
}

func (Reading) TableName() string { return "fx_rate_readings" }

const (
	maxSourceName = 64
	// clockSkew is how far ahead a source's clock may be.
	clockSkew = 5 * time.Minute
)

// SetRate records an admin's rate for src→tgt (1 src = rate tgt) as the given source's, now.
func (e *FXEngine) SetRate(src, tgt, rate, source, actor string) (time.Time, error) {
	return e.Record(src, tgt, rate, source, actor, e.now())
}

// Record stores what a source says about a pair. A reading older than the one
// stored for that source changes nothing.
func (e *FXEngine) Record(src, tgt, rate, source, actor string, observedAt time.Time) (time.Time, error) {
	src, tgt, err := normalizePair(src, tgt)
	if err != nil {
		return time.Time{}, err
	}
	if src == tgt {
		return time.Time{}, ErrUnsupportedCurrencyPair
	}
	rate = strings.TrimSpace(rate)
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() <= 0 || strings.ContainsAny(rate, "/eE") {
		return time.Time{}, fmt.Errorf("%w: %q", ErrInvalidRate, rate)
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" || len(source) > maxSourceName {
		return time.Time{}, fmt.Errorf("%w: a source of at most %d characters is required", ErrInvalidRate, maxSourceName)
	}
	observedAt = observedAt.UTC()
	if observedAt.After(e.now().Add(clockSkew)) {
		return time.Time{}, fmt.Errorf("%w: %s published it in the future (%s)", ErrInvalidRate, source, observedAt.Format(time.RFC3339))
	}
	row := Reading{Pair: pairKey(src, tgt), Source: source, Rate: rate, ObservedAt: observedAt, UpdatedBy: actor}
	err = e.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "pair"}, {Name: "source"}},
		DoUpdates: clause.AssignmentColumns([]string{"rate", "observed_at", "updated_by"}),
		Where:     clause.Where{Exprs: []clause.Expression{gorm.Expr("excluded.observed_at >= fx_rate_readings.observed_at")}},
	}).Create(&row).Error
	return observedAt, err
}

// LastObserved is the time of a source's newest rate; zero when it has none.
func (e *FXEngine) LastObserved(source string) (time.Time, error) {
	var last []Reading
	err := e.db.Where("source = ?", source).Order("observed_at DESC").Limit(1).Find(&last).Error
	if err != nil || len(last) == 0 {
		return time.Time{}, err
	}
	return last[0].ObservedAt, nil
}

// RemoveSource forgets what a source said about a pair.
func (e *FXEngine) RemoveSource(src, tgt, source string) error {
	src, tgt, err := normalizePair(src, tgt)
	if err != nil {
		return err
	}
	res := e.db.Where("pair = ? AND source = ?", pairKey(src, tgt), strings.ToLower(strings.TrimSpace(source))).Delete(&Reading{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrUnsupportedCurrencyPair
	}
	return res.Error
}

// States of a reading when the pair's rate is worked out.
const (
	ReadingUsed    = "USED"
	ReadingStale   = "STALE"
	ReadingOutlier = "OUTLIER"
)

// ReadingView is one source's rate in the direction asked for.
type ReadingView struct {
	Source     string
	Rate       *big.Rat
	ObservedAt time.Time
	UpdatedBy  string
	State      string
}

// market is what the sources say about a pair together.
type market struct {
	base     *big.Rat // median of the readings used; with a refusal, of what there is (display only)
	sources  string   // names of the readings used
	asOf     time.Time
	readings []ReadingView
	refusal  error // why the rate must not be used
}

// market takes the median of the fresh readings of a pair, leaves out those
// further than the band from it, and takes the median of the rest. It needs
// MinSources of them. A source that gives the reverse pair counts too, inverted.
//
// It is worked out in the direction most sources give, and turned round for the
// other: the mean of two rates is not the inverse of the mean of their inverses,
// and both directions must be one rate.
func (e *FXEngine) market(src, tgt string) (*market, error) {
	var rows []Reading
	if err := e.db.Where("pair IN ?", []string{pairKey(src, tgt), pairKey(tgt, src)}).Order("source, observed_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	given := 0
	for _, row := range rows {
		if row.Pair == pairKey(src, tgt) {
			given++
		}
	}
	if back := len(rows) - given; back > given || (back == given && src > tgt) {
		m, err := e.settle(rows, tgt, src)
		if err != nil {
			return nil, err
		}
		m.base.Inv(m.base)
		for i := range m.readings {
			m.readings[i].Rate = new(big.Rat).Inv(m.readings[i].Rate)
		}
		return m, nil
	}
	return e.settle(rows, src, tgt)
}

// settle works out the rate for src→tgt from the rows of the pair, in either direction.
func (e *FXEngine) settle(rows []Reading, src, tgt string) (*market, error) {
	m := &market{}
	for _, row := range rows {
		if n := len(m.readings); n > 0 && m.readings[n-1].Source == row.Source {
			continue // it gives both directions: the newest counts
		}
		r, ok := new(big.Rat).SetString(row.Rate)
		if !ok || r.Sign() <= 0 {
			return nil, fmt.Errorf("%w: stored %s %s = %q", ErrInvalidRate, row.Source, row.Pair, row.Rate)
		}
		if row.Pair != pairKey(src, tgt) {
			r = new(big.Rat).Inv(r)
		}
		state := ReadingUsed
		if e.now().Sub(row.ObservedAt) > e.cfg.MaxRateAge {
			state = ReadingStale
		}
		m.readings = append(m.readings, ReadingView{Source: row.Source, Rate: r, ObservedAt: row.ObservedAt, UpdatedBy: row.UpdatedBy, State: state})
	}
	if len(m.readings) == 0 {
		return nil, ErrUnsupportedCurrencyPair
	}

	fresh := m.used()
	if len(fresh) == 0 {
		m.refusal = ErrRateStale
		m.base, m.asOf, m.sources = describe(m.readings)
		return m, nil
	}
	middle := median(fresh)
	if e.cfg.BandBps > 0 {
		for i := range m.readings {
			if r := &m.readings[i]; r.State == ReadingUsed && outside(r.Rate, middle, e.cfg.BandBps) {
				r.State = ReadingOutlier
			}
		}
	}
	used := m.used()
	if need := max(e.cfg.MinSources, 1); len(used) < need {
		m.refusal = fmt.Errorf("%w: %d of the %d needed (%d fresh)", ErrTooFewSources, len(used), need, len(fresh))
		m.base, m.asOf, m.sources = describe(fresh)
		return m, nil
	}
	m.base, m.asOf, m.sources = describe(used)
	return m, nil
}

func (m *market) used() []ReadingView {
	var out []ReadingView
	for _, r := range m.readings {
		if r.State == ReadingUsed {
			out = append(out, r)
		}
	}
	return out
}

// describe returns the median, the oldest time and the names of the readings.
func describe(rs []ReadingView) (*big.Rat, time.Time, string) {
	asOf, names := rs[0].ObservedAt, make([]string, 0, len(rs))
	for _, r := range rs {
		if r.ObservedAt.Before(asOf) {
			asOf = r.ObservedAt
		}
		names = append(names, r.Source)
	}
	return median(rs), asOf, strings.Join(names, ", ")
}

// median returns a new number; of an even count it is the mean of the two in the middle.
func median(rs []ReadingView) *big.Rat {
	sorted := make([]*big.Rat, 0, len(rs))
	for _, r := range rs {
		sorted = append(sorted, r.Rate)
	}
	slices.SortFunc(sorted, (*big.Rat).Cmp)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return new(big.Rat).Set(sorted[mid])
	}
	sum := new(big.Rat).Add(sorted[mid-1], sorted[mid])
	return sum.Quo(sum, big.NewRat(2, 1))
}

// outside reports whether r is more than band basis points away from middle.
func outside(r, middle *big.Rat, bandBps int64) bool {
	gap := new(big.Rat).Sub(r, middle)
	limit := new(big.Rat).Mul(middle, big.NewRat(bandBps, 10000))
	return gap.Abs(gap).Cmp(limit) > 0
}

// RateView is a pair as the admin console shows it.
type RateView struct {
	Source, Target string
	Base           string
	From           string // the sources used
	UpdatedAt      time.Time
	UpdatedBy      string // when a single admin entry is all there is
	Refusal        string // why quotes are refused; empty when they are not
	Readings       []ReadingView
}

// ListRates returns every pair some source gives, with the rate in use.
func (e *FXEngine) ListRates() ([]RateView, error) {
	var pairs []string
	if err := e.db.Model(&Reading{}).Distinct().Order("pair").Pluck("pair", &pairs).Error; err != nil {
		return nil, err
	}
	out := make([]RateView, 0, len(pairs))
	for _, pair := range pairs {
		src, tgt, ok := strings.Cut(pair, "_")
		if !ok {
			return nil, fmt.Errorf("%w: stored pair %q", ErrInvalidRate, pair)
		}
		m, err := e.market(src, tgt)
		if errors.Is(err, ErrUnsupportedCurrencyPair) {
			continue // removed in between
		}
		if err != nil {
			return nil, err
		}
		v := RateView{
			Source: src, Target: tgt, Base: RateString(m.base),
			From: m.sources, UpdatedAt: m.asOf, Readings: m.readings,
		}
		if len(m.readings) == 1 {
			v.UpdatedBy = m.readings[0].UpdatedBy
		}
		if m.refusal != nil {
			v.Refusal = m.refusal.Error()
		}
		out = append(out, v)
	}
	return out, nil
}
