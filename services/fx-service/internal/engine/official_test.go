package engine

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOfficialRate_IsShownOrTheQuoteIsRefused(t *testing.T) {
	const h = time.Hour
	market := []reading{{"USD_ETB", "a", "160", h}, {"USD_ETB", "b", "160", h}, {"USD_KES", "a", "128", h}, {"USD_KES", "b", "128", h}}
	etb := []OfficialRate{{Currency: "ETB", Source: "nbe"}}
	for _, c := range []struct {
		name     string
		extra    []reading
		src, tgt string
		official []OfficialRate
		rate     string // "" = refused
	}{
		{"against the pivot, as a central bank gives it", []reading{{"USD_ETB", "nbe", "100", h}}, "ETB", "KES", etb, "1.28"}, // an outlier, and still official
		{"the same the other way", []reading{{"USD_ETB", "nbe", "100", h}}, "KES", "ETB", etb, "0.78125"},
		{"for the pair itself", []reading{{"USD_ETB", "nbe", "100", h}, {"KES_ETB", "nbe", "2", h}, {"KES_ETB", "a", "1.25", h}, {"KES_ETB", "b", "1.25", h}}, "KES", "ETB", etb, "2"},
		{"none", nil, "ETB", "KES", etb, ""},
		{"too old", []reading{{"USD_ETB", "nbe", "100", 25 * h}}, "ETB", "KES", etb, ""},
		{"of a currency that is not converted", []reading{{"USD_ETB", "nbe", "100", h}}, "ETB", "KES", []OfficialRate{{Currency: "NGN", Source: "nbe"}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := testEngine(t)
			e.cfg.Pivot = "USD"
			for _, r := range append(append([]reading{}, market...), c.extra...) {
				_, err := e.Record(r.pair[:3], r.pair[4:], r.rate, r.source, "", t0.Add(-r.age))
				require.NoError(t, err)
			}
			_, err := e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "ETB", TargetCurrency: "KES"})
			require.NoError(t, err)
			req := LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: c.src, Target: c.tgt, Amount: 100000}
			without, err := e.LockRate(context.Background(), req)
			require.NoError(t, err)
			req.Official = c.official
			l, err := e.LockRate(context.Background(), req)
			if c.rate == "" {
				require.ErrorIs(t, err, ErrNoOfficialRate)
				return
			}
			require.NoError(t, err)
			require.Len(t, l.Official, 1)
			require.Equal(t, c.rate, l.Official[0].Rate)
			require.Equal(t, without.ConvertedMinor, l.ConvertedMinor, "it does not change the price")
		})
	}
}
