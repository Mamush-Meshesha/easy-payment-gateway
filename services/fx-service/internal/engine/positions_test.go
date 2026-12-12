package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakePositions map[string]int64

func (f fakePositions) Positions(context.Context, string) (map[string]int64, error) {
	if f == nil {
		return nil, errors.New("ledger down")
	}
	out := map[string]int64{}
	for k, v := range f {
		out[k] = v
	}
	return out, nil
}

// 10.00 USD become 1,000.00 ETB: long 1000 USD cents, short 100000 ETB santim.
func TestPositionLimits(t *testing.T) {
	for _, c := range []struct {
		name     string
		env      string
		open     fakePositions
		usd, etb int64 // limits; 0 = none
		src, tgt string
		amount   int64
		err      error
	}{
		{"within both limits", "LIVE", fakePositions{}, 1000, 100000, "USD", "ETB", 1000, nil},
		{"too long in what is collected", "LIVE", fakePositions{"USD": 1}, 1000, 100000, "USD", "ETB", 1000, ErrPositionLimit},
		{"too short in what is paid out", "LIVE", fakePositions{"ETB": -1}, 1000, 100000, "USD", "ETB", 1000, ErrPositionLimit},
		{"the way back passes, however far over", "LIVE", fakePositions{"USD": 9000, "ETB": -900000}, 1000, 100000, "ETB", "USD", 100000, nil},
		{"not if it overshoots to the other side", "LIVE", fakePositions{"USD": 100, "ETB": -100}, 1000, 100000, "ETB", "USD", 200000, ErrPositionLimit},
		{"LIVE needs limits", "LIVE", fakePositions{}, 1000, 0, "USD", "ETB", 1000, ErrNoPositionLimit},
		{"an unknown environment is LIVE", "", fakePositions{}, 0, 0, "USD", "ETB", 1000, ErrNoPositionLimit},
		{"TEST needs none", "TEST", nil, 0, 0, "USD", "ETB", 1000, nil},
		{"TEST keeps those it has", "test", fakePositions{"USD": 1}, 1000, 0, "USD", "ETB", 1000, ErrPositionLimit},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := testEngine(t)
			e.SetPositions(c.open)
			for _, s := range []string{"a", "b"} {
				e.SetRate("USD", "ETB", "100", s, "")
			}
			e.SetSpread(Spread{CorridorID: testCorridor, SourceCurrency: "USD", TargetCurrency: "ETB"})
			env := "LIVE"
			if c.env == "TEST" || c.env == "test" {
				env = "TEST"
			}
			for cur, limit := range map[string]int64{"USD": c.usd, "ETB": c.etb} {
				if limit > 0 {
					require.NoError(t, e.SetPositionLimit(env, cur, limit, "admin-1"))
				}
			}
			_, err := e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: c.env, Source: c.src, Target: c.tgt, Amount: c.amount})
			if c.err != nil {
				require.ErrorIs(t, err, c.err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestPositionLimits_LedgerDownRefuses(t *testing.T) {
	e, _ := testEngine(t)
	for _, s := range []string{"a", "b"} {
		e.SetRate("USD", "ETB", "100", s, "")
	}
	for _, cur := range []string{"USD", "ETB"} {
		require.NoError(t, e.SetPositionLimit("LIVE", cur, 1e12, "admin-1"))
	}
	lock := func() error {
		_, err := e.LockRate(context.Background(), LockRequest{CorridorID: testCorridor, Environment: "LIVE", Source: "USD", Target: "ETB", Amount: 1000})
		return err
	}
	require.Error(t, lock(), "not connected")
	e.SetPositions(fakePositions(nil))
	require.Error(t, lock(), "no answer")
}

func TestListPositions(t *testing.T) {
	e, _ := testEngine(t)
	e.SetPositions(fakePositions{"ETB": -80, "KES": 79, "USD": 100, "UGX": 5})
	for _, cur := range []string{"ETB", "KES", "USD", "GHS"} {
		require.NoError(t, e.SetPositionLimit("TEST", cur, 100, "admin-1"))
	}
	list, err := e.ListPositions(context.Background(), "TEST")
	require.NoError(t, err)
	got := map[string]string{}
	for _, p := range list {
		got[p.Currency] = p.State
	}
	require.Equal(t, map[string]string{"ETB": PositionNear, "KES": PositionOK, "USD": PositionOver, "GHS": PositionOK, "UGX": PositionNoLimit}, got)
	_, err = e.ListPositions(context.Background(), "")
	require.ErrorIs(t, err, ErrInvalidLimit)
	for _, bad := range []error{e.SetPositionLimit("", "ETB", 1, ""), e.SetPositionLimit("LIVE", "ZZZ", 1, ""), e.SetPositionLimit("LIVE", "ETB", 0, "")} {
		require.Error(t, bad)
	}
}
