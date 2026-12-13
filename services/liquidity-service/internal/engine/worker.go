package engine

import (
	"context"
	"log"
	"time"
)

// Start runs the covers, balances and netting cycles at their intervals until
// ctx ends. Each has its own loop: a slow partner does not hold up payouts.
func (e *Engine) Start(ctx context.Context) {
	log.Printf("Liquidity: covers every %s, balances every %s, nets every %s", e.cfg.CoverEvery, e.cfg.BalanceEvery, e.cfg.NetEvery)
	go every(ctx, e.cfg.BalanceEvery, e.RefreshBalances)
	go every(ctx, e.cfg.CoverEvery, e.RunCover)
	go onTheClock(ctx, e.cfg.NetEvery, e.RunNetting)
	go every(ctx, e.cfg.SendEvery, e.RunBanks)
}

func every(ctx context.Context, interval time.Duration, run func(context.Context)) {
	run(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run(ctx)
		}
	}
}

// onTheClock runs at whole multiples of interval (UTC), not counted from the
// start: a service that restarts more often than the interval must still net.
func onTheClock(ctx context.Context, interval time.Duration, run func(context.Context)) {
	for {
		timer := time.NewTimer(time.Until(nextRun(time.Now(), interval)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			run(ctx)
		}
	}
}

func nextRun(now time.Time, interval time.Duration) time.Time {
	return now.Truncate(interval).Add(interval)
}
