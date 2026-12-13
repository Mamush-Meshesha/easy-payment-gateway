package engine

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPivot(t *testing.T) {
	const h = time.Hour
	legs := []reading{{"USD_ETB", "a", "160", h}, {"USD_ETB", "b", "162", 3 * h}, {"USD_KES", "a", "130", h}, {"USD_KES", "b", "130", h}}
	for _, c := range []struct {
		name  string
		pivot string
		extra []reading
		drop  int // last readings of legs left out
		rate  string
		via   string
		err   error
	}{
		{"no direct rate", "USD", nil, 0, "0.807453416149", "USD", nil}, // 130 / 161
		{"a direct rate wins", "USD", []reading{{"ETB_KES", "a", "0.8", h}, {"KES_ETB", "b", "1.25", h}}, 0, "0.8", "", nil},
		{"a direct rate that is refused stays refused", "USD", []reading{{"ETB_KES", "a", "0.8", h}}, 0, "", "", ErrTooFewSources},
		{"one leg has one source", "USD", nil, 1, "", "", ErrTooFewSources},
		{"one leg is missing", "USD", nil, 2, "", "", ErrUnsupportedCurrencyPair},
		{"switched off", "", nil, 0, "", "", ErrUnsupportedCurrencyPair},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := testEngine(t)
			e.cfg.Pivot = c.pivot
			for _, r := range append(append([]reading{}, legs[:len(legs)-c.drop]...), c.extra...) {
				_, err := e.Record(r.pair[:3], r.pair[4:], r.rate, r.source, "", t0.Add(-r.age))
				require.NoError(t, err)
			}
			_, err := e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "ETB", TargetCurrency: "KES"})
			require.NoError(t, err)
			l, err := e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: "ETB", Target: "KES", Amount: 1000000})
			if c.err != nil {
				require.ErrorIs(t, err, c.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{c.rate, c.via}, []string{l.BaseRate, l.Pivot})
			if c.via == "" {
				return
			}
			require.Equal(t, int64(807453), l.ConvertedMinor, "floored once, at the end")
			require.Equal(t, "ETB_USD: a, b; USD_KES: a, b", l.RateSource)
			q, _ := e.GetRate("ETB", "KES")
			require.True(t, q.UpdatedAt.Equal(t0.Add(-3*h)), "as old as its oldest source")
		})
	}
}
