package tests

import (
	"context"
	"io"
	"log"
	"testing"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/risk"
)

// MinStopFrac must refuse entries whose budget-implied stop distance
// (budget/gross) is inside the floor: stops inside noise are paid churn.
func TestMinStopFracBlocksThinBudgetEntries(t *testing.T) {
	market := "binance|BTCUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		market: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 300_000,
	})
	// budget ~3k over a ~290k target = ~1% stop distance; 5% floor blocks it
	eng := engine.New(engine.Config{
		RebalanceFrac: 0.10, MinOrderNotional: 100,
		EmulateStops: true, MinStopFrac: 0.05,
	}, []engine.MarketConfig{{ID: market, MaxNotional: 290_000, Ensemble: trendUp()}}, env, exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100_000.0
	for i := 0; i < 40; i++ {
		price += 200
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
	}
	if size, _ := acct.PositionSize(market); size != 0 {
		t.Fatalf("stop distance under the 5%% floor should block all entries, got position %v", size)
	}
}

// After a ratchet stop-out (profit lock, so no daily pause) the cooloff must
// block same-signal re-entry until it expires.
func TestStopCooloffBlocksReentry(t *testing.T) {
	market := "binance|BTCUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		market: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 300_000,
	})
	eng := engine.New(engine.Config{
		RebalanceFrac: 0.10, MinOrderNotional: 100,
		EmulateStops: true, ProfitTriggerFrac: 0.02, ProfitTrailFrac: 0.015,
		StopCooloff: 3 * time.Minute,
	}, []engine.MarketConfig{{ID: market, MaxNotional: 50_000, Ensemble: trendUp()}}, env, exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100_000.0
	for i := 0; i < 40; i++ {
		price += 200
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 40; i < 43; i++ {
		price += 800
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
	}
	size, entry := acct.PositionSize(market)
	if size <= 0 {
		t.Fatal("expected long position before the stop")
	}
	if unreal := (price - entry) * size; unreal < 2000 {
		t.Skipf("run-up too small to arm the ratchet: %v", unreal)
	}

	// dip through the profit lock but stay above the budget stop: flattens
	// at a locked PROFIT, so no daily pause interferes with the cooloff
	lock := syntheticCandleAt(43, price)
	lock.Low = entry + 500
	if err := eng.OnCandle(ctx, lock); err != nil {
		t.Fatal(err)
	}
	if s, _ := acct.PositionSize(market); s != 0 {
		t.Fatalf("ratchet lock should have flattened, still %v", s)
	}
	if eng.Paused() {
		t.Fatal("profit-lock exit must not trigger the daily pause")
	}

	// bars 44-45 land inside the 3m cooloff: the still-bullish signal must not re-enter
	for i := 44; i < 46; i++ {
		price += 200
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
		if s, _ := acct.PositionSize(market); s != 0 {
			t.Fatalf("re-entered during cooloff at bar %d: %v", i, s)
		}
	}
	for i := 46; i < 49; i++ {
		price += 200
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := acct.PositionSize(market); s == 0 {
		t.Fatal("cooloff should have expired and allowed re-entry")
	}
}
