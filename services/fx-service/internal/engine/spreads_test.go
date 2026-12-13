package engine

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLockRate_TakesTheCorridorsMargin(t *testing.T) {
	for _, c := range []struct {
		name              string
		bps, min, max     int64
		src, tgt          string
		amount            int64
		converted, margin int64
		rate              string
	}{
		// 1 USD = 100 ETB: $10.00 is worth 1,000.00 ETB.
		{"basis points", 200, 0, 0, "USD", "ETB", 1000, 98000, 2000, "98"},
		{"no margin", 0, 0, 0, "USD", "ETB", 1000, 100000, 0, "100"},
		{"at least the minimum", 200, 5000, 0, "USD", "ETB", 1000, 95000, 5000, "95"},
		{"at most the maximum", 200, 0, 1500, "USD", "ETB", 1000, 98500, 1500, "98.5"},
		{"within the limits", 200, 1000, 3000, "USD", "ETB", 1000, 98000, 2000, "98"},
		{"back: basis points only", 200, 5000, 6000, "ETB", "USD", 100000, 980, 20, "0.0098"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := testEngine(t)
			e.SetRate("USD", "ETB", "100", "nbe", "")
			e.SetRate("USD", "ETB", "100", "bank", "")
			_, err := e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "usd", TargetCurrency: "ETB", SpreadBps: c.bps, MinMargin: c.min, MaxMargin: c.max})
			require.NoError(t, err)
			l, err := e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: c.src, Target: c.tgt, Amount: c.amount})
			require.NoError(t, err)
			require.Equal(t, []any{c.converted, c.margin, c.rate}, []any{l.ConvertedMinor, l.SpreadCost, l.EffectiveRate})
		})
	}
}

func TestLockRate_Refuses(t *testing.T) {
	e, _ := testEngine(t)
	e.SetRate("USD", "ETB", "100", "nbe", "")
	e.SetRate("USD", "ETB", "100", "bank", "")
	e.SetRate("KES", "ETB", "1", "nbe", "")
	e.SetRate("KES", "ETB", "1", "bank", "")
	const other = "11111111-1111-5111-8111-111111111111"
	_, err := e.LockRate(context.Background(), LockRequest{CorridorID: other, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 1000})
	require.ErrorIs(t, err, ErrNoSpread, "no default spread")
	_, err = e.LockRate(context.Background(), LockRequest{CorridorID: "", Environment: "TEST", Source: "USD", Target: "ETB", Amount: 1000})
	require.ErrorIs(t, err, ErrNoSpread)
	_, err = e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: "KES", Target: "ETB", Amount: 1000})
	require.ErrorIs(t, err, ErrRateLockMismatch, "another corridor's currencies")
	_, err = e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 0})
	require.ErrorIs(t, err, ErrAmountTooSmall)
	e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "USD", TargetCurrency: "ETB", MinMargin: 100000})
	_, err = e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 1000})
	require.ErrorIs(t, err, ErrAmountTooSmall, "the least margin takes all of it")

	// A lock belongs to its corridor.
	e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "USD", TargetCurrency: "ETB", SpreadBps: 100})
	l, err := e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 1000})
	require.NoError(t, err)
	_, err = e.ConsumeLock(l.LockID, other, "USD", "ETB", 1000, "pay-1")
	require.ErrorIs(t, err, ErrRateLockMismatch)
	_, err = e.ConsumeLock(l.LockID, testCorridor, "USD", "ETB", 1000, "pay-1")
	require.NoError(t, err)
}

func TestSetSpread_Validates(t *testing.T) {
	e, _ := testEngine(t)
	ok := Spread{CorridorID: testCorridor, SourceCurrency: "USD", TargetCurrency: "ETB", SpreadBps: 50, MinMargin: 1, MaxMargin: 2, UpdatedBy: "admin-1"}
	_, err := e.SetSpread(ok)
	require.NoError(t, err)
	for name, change := range map[string]func(*Spread){
		"corridor":         func(s *Spread) { s.CorridorID = "x" },
		"negative":         func(s *Spread) { s.SpreadBps = -1 },
		"everything":       func(s *Spread) { s.SpreadBps = 10000 },
		"min above max":    func(s *Spread) { s.MinMargin = 3 },
		"negative margin":  func(s *Spread) { s.MinMargin = -1 },
		"one currency":     func(s *Spread) { s.TargetCurrency = "USD" },
		"no such currency": func(s *Spread) { s.TargetCurrency = "ZZZ" },
	} {
		bad := ok
		change(&bad)
		_, err := e.SetSpread(bad)
		require.Error(t, err, name)
	}
	list, err := e.ListSpreads()
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, int64(50), list[0].SpreadBps)
}

// The payer's amount is the least in whole units that brings what was asked.
func TestLockRate_ForAnAmountToReceive(t *testing.T) {
	for _, c := range []struct {
		name           string
		bps, min, max  int64
		src, tgt, rate string
		target, amount int64
	}{
		{"exact", 0, 0, 0, "USD", "ETB", "100", 100000, 1000},
		{"rounded up", 0, 0, 0, "USD", "ETB", "100", 100001, 1100},
		{"with the spread", 200, 0, 0, "USD", "ETB", "100", 98000, 1000},
		{"one more", 200, 0, 0, "USD", "ETB", "100", 98001, 1100},
		{"with the least margin", 0, 5000, 0, "USD", "ETB", "100", 5000, 100},
		{"no decimals", 100, 0, 0, "UGX", "KES", "0.035", 100000, 28861},
		{"very little", 0, 0, 0, "USD", "ETB", "100", 1, 100},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := testEngine(t)
			e.SetRate(c.src, c.tgt, c.rate, "nbe", "")
			e.SetRate(c.src, c.tgt, c.rate, "bank", "")
			_, err := e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: c.src, TargetCurrency: c.tgt, SpreadBps: c.bps, MinMargin: c.min, MaxMargin: c.max})
			require.NoError(t, err)
			l, err := e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: c.src, Target: c.tgt, TargetAmount: c.target})
			require.NoError(t, err)
			require.Equal(t, c.amount, l.AmountMinor)
			require.GreaterOrEqual(t, l.ConvertedMinor, c.target)
			_, err = e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "TEST", Source: c.src, Target: c.tgt, Amount: 1000, TargetAmount: c.target})
			require.Error(t, err, "one of the two")
		})
	}
}
