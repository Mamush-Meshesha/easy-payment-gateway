package engine

import (
	"context"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const testCorridor = "ec07b206-b58b-53f1-9907-fe599aab132d"

var t0 = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

func testEngine(t *testing.T) (*FXEngine, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, Migrate(db))
	e := NewFXEngine(db, Config{MaxRateAge: 24 * time.Hour, LockTTL: time.Minute, MinSources: 2, BandBps: 200})
	e.SetClock(func() time.Time { return t0 })
	_, err = e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "USD", TargetCurrency: "ETB", SpreadBps: 100})
	require.NoError(t, err)
	return e, db
}

type reading struct {
	pair, source, rate string
	age                time.Duration
}

func TestMedianOfTheSourcesThatAgree(t *testing.T) {
	const h = time.Hour
	for _, c := range []struct {
		name     string
		readings []reading
		rate     string // "" = refused
		err      error
		states   map[string]string
	}{
		{"two sources: the mean", []reading{{"USD_ETB", "nbe", "100", h}, {"USD_ETB", "bank", "102", 2 * h}}, "101", nil, nil},
		{"three sources: the middle", []reading{{"USD_ETB", "nbe", "100", h}, {"USD_ETB", "bank", "101", h}, {"USD_ETB", "agg", "101.5", h}}, "101", nil, nil},
		{"one source", []reading{{"USD_ETB", "nbe", "100", h}}, "", ErrTooFewSources, nil},
		{"a wrong source is left out", []reading{{"USD_ETB", "nbe", "100", h}, {"USD_ETB", "bank", "101", h}, {"USD_ETB", "agg", "1010", h}}, "100.5", nil,
			map[string]string{"agg": ReadingOutlier, "nbe": ReadingUsed, "bank": ReadingUsed}},
		{"two sources that disagree", []reading{{"USD_ETB", "nbe", "100", h}, {"USD_ETB", "bank", "110", h}}, "", ErrTooFewSources, nil},
		{"a stale source does not count", []reading{{"USD_ETB", "nbe", "100", h}, {"USD_ETB", "bank", "101", 25 * h}}, "", ErrTooFewSources,
			map[string]string{"nbe": ReadingUsed, "bank": ReadingStale}},
		{"all stale", []reading{{"USD_ETB", "nbe", "100", 25 * h}, {"USD_ETB", "bank", "101", 25 * h}}, "", ErrRateStale, nil},
		{"the reverse pair counts too", []reading{{"USD_ETB", "nbe", "100", h}, {"ETB_USD", "bank", "0.01", h}}, "100", nil, nil},
		{"one source in both directions is one source", []reading{{"USD_ETB", "nbe", "100", 2 * h}, {"ETB_USD", "nbe", "0.01", h}}, "", ErrTooFewSources, nil},
		{"nobody gives it", nil, "", ErrUnsupportedCurrencyPair, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := testEngine(t)
			for _, r := range c.readings {
				_, err := e.Record(r.pair[:3], r.pair[4:], r.rate, r.source, "", t0.Add(-r.age))
				require.NoError(t, err)
			}
			q, err := e.GetRate("USD", "ETB")
			if c.err != nil {
				require.ErrorIs(t, err, c.err)
				_, err = e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 100})
				require.ErrorIs(t, err, c.err, "no lock either")
			} else {
				require.NoError(t, err)
				require.Equal(t, c.rate, RateString(q.BaseRate))
			}
			if c.states != nil {
				m, err := e.market("USD", "ETB")
				require.NoError(t, err)
				for _, r := range m.readings {
					require.Equal(t, c.states[r.Source], r.State, r.Source)
				}
			}
		})
	}
}

func TestRecord(t *testing.T) {
	e, _ := testEngine(t)
	record := func(rate, source string, at time.Time) error {
		_, err := e.Record("USD", "ETB", rate, source, "", at)
		return err
	}
	require.NoError(t, record("100", "nbe", t0))
	require.NoError(t, record("101", "bank", t0.Add(-time.Hour)))
	require.NoError(t, record("90", "nbe", t0.Add(-2*time.Hour)), "an older answer is ignored")
	q, err := e.GetRate("USD", "ETB")
	require.NoError(t, err)
	require.Equal(t, "100.5", RateString(q.BaseRate))
	require.Equal(t, "bank, nbe", q.Source)
	require.True(t, q.UpdatedAt.Equal(t0.Add(-time.Hour)), "as old as its oldest source")

	require.NoError(t, record("101", " NBE ", t0), "the same source, however it is written")
	require.NoError(t, e.RemoveSource("USD", "ETB", "bank"))
	_, err = e.GetRate("USD", "ETB")
	require.ErrorIs(t, err, ErrTooFewSources)
	require.Error(t, e.RemoveSource("USD", "ETB", "bank"))

	for _, bad := range []error{record("0", "x", t0), record("-1", "x", t0), record("1/3", "x", t0), record("1", " ", t0), record("1", "x", t0.Add(time.Hour))} {
		require.ErrorIs(t, bad, ErrInvalidRate)
	}
}

func TestListRates_SaysWhyAPairIsRefused(t *testing.T) {
	e, _ := testEngine(t)
	e.SetRate("USD", "ETB", "100", "nbe", "admin-1")
	list, err := e.ListRates()
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "100", list[0].Base)
	require.Contains(t, list[0].Refusal, "1 of the 2 needed")
	e.SetRate("USD", "ETB", "101", "bank", "admin-1")
	list, _ = e.ListRates()
	require.Empty(t, list[0].Refusal)
	require.Len(t, list[0].Readings, 2)
}

// A pair's only rate becomes the reading of its source, once.
func TestMigrate_MovesTheOldRates(t *testing.T) {
	e, db := testEngine(t)
	require.NoError(t, db.Exec(`CREATE TABLE fx_rates (pair text PRIMARY KEY, rate text, source text, updated_at datetime, updated_by text)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO fx_rates VALUES ('USD_ETB', '100', ' NBE', ?, NULL)`, t0).Error)
	require.NoError(t, Migrate(db))
	_, err := e.GetRate("USD", "ETB")
	require.True(t, errors.Is(err, ErrTooFewSources), "%v", err)
	e.SetRate("USD", "ETB", "101", "bank", "")
	_, err = e.GetRate("USD", "ETB")
	require.NoError(t, err)
	require.NoError(t, e.RemoveSource("USD", "ETB", "nbe"))
	require.NoError(t, Migrate(db))
	require.Error(t, e.RemoveSource("USD", "ETB", "nbe"), "a removed source does not come back")
}

// Both directions are one rate, also when the sources differ.
func TestRate_IsTheSameBothWays(t *testing.T) {
	e, _ := testEngine(t)
	e.SetRate("USD", "ETB", "100", "nbe", "")
	e.SetRate("USD", "ETB", "102", "bank", "")
	there, err := e.GetRate("USD", "ETB")
	require.NoError(t, err)
	back, err := e.GetRate("ETB", "USD")
	require.NoError(t, err)
	require.Equal(t, "101", RateString(there.BaseRate))
	require.Equal(t, "1", RateString(new(big.Rat).Mul(there.BaseRate, back.BaseRate)))
	list, err := e.ListRates()
	require.NoError(t, err)
	require.Equal(t, "101", list[0].Base)
	require.Equal(t, "102", RateString(list[0].Readings[0].Rate), "what the source said")
}
