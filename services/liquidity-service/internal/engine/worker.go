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
	go every(ctx, e.cfg.BalanceEvery, true, e.RefreshBalances)
	go every(ctx, e.cfg.CoverEvery, true, e.RunCover)
	go every(ctx, e.cfg.NetEvery, false, e.RunNetting)
	go every(ctx, e.cfg.SendEvery, true, e.RunBanks)
}

func every(ctx context.Context, interval time.Duration, now bool, run func(context.Context)) {
	if now {
		run(ctx)
	}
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
