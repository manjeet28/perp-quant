package tests

import (
	"context"
	"io"
	"log"
	"math"
	"testing"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
)

func candleFor(symbol string, i int, price, low float64) core.Candle {
	base := int64(1_757_500_000_000)
	return core.Candle{
		Provider: "binance", Symbol: symbol, Interval: "1m",
		OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
		Open: price, High: price + 10, Low: low, Close: price, Volume: 1, Final: true,
	}
}

// With two open positions the emulated budget stop must split the stop budget
// by notional share instead of granting the full budget to each market.
func TestEmulatedStopBudgetShared(t *testing.T) {
	a, b := "binance|BTCUSDT", "binance|ETHUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		a: {Class: core.Crypto, OpenInterestUsd: 1e9},
		b: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 300_000,
	})
	mk := func(id string) engine.MarketConfig {
		return engine.MarketConfig{ID: id, MaxNotional: 50_000, Ensemble: &signal.Ensemble{
			Members: []signal.Weighted{{Signal: signal.NewMomentum(5, 15), Weight: 1}},
		}}
	}
	eng := engine.New(engine.Config{
		RebalanceFrac: 0.10, MinOrderNotional: 100, EmulateStops: true,
	}, []engine.MarketConfig{mk(a), mk(b)}, env, exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100_000.0
	for i := 0; i < 40; i++ {
		price += 200
		if err := eng.OnCandle(ctx, candleFor("BTCUSDT", i, price, price-10)); err != nil {
			t.Fatal(err)
		}
		if err := eng.OnCandle(ctx, candleFor("ETHUSDT", i, price, price-10)); err != nil {
			t.Fatal(err)
		}
	}
	sa, _ := acct.PositionSize(a)
	sb, _ := acct.PositionSize(b)
	if sa <= 0 || sb <= 0 {
		t.Fatalf("expected two long positions, got %v / %v", sa, sb)
	}

	// A dip that would survive a full-budget stop but must trip a half-budget
	// stop: full budget lets the position lose `budget` from the mark, shared
	// only half. The trend signal may legitimately re-enter on the same bar,
	// so assert on the stop fill, not the end-of-bar position.
	budget := env.StopBudget()
	fullStop := price - budget/sa
	halfStop := price - budget/2/sa
	dipLow := (fullStop + halfStop) / 2
	fillsBefore := len(acct.Fills)
	if err := eng.OnCandle(ctx, candleFor("BTCUSDT", 40, price, dipLow)); err != nil {
		t.Fatal(err)
	}
	var stopFill *execsim.Fill
	for i := fillsBefore; i < len(acct.Fills); i++ {
		f := acct.Fills[i]
		if f.Market == a && f.Realized < 0 {
			stopFill = &acct.Fills[i]
		}
	}
	if stopFill == nil {
		t.Fatalf("shared-budget stop at %v should have fired on dip to %v (full-budget stop %v would not)", halfStop, dipLow, fullStop)
	}
	if math.Abs(stopFill.Price-halfStop) > price*0.005 {
		t.Fatalf("stop fill at %v, want ~%v (half budget); full-budget stop would sit at %v", stopFill.Price, halfStop, fullStop)
	}
	for i := fillsBefore; i < len(acct.Fills); i++ {
		if f := acct.Fills[i]; f.Market == b && f.Realized != 0 {
			t.Fatalf("ETH position touched by BTC's stop: %+v", f)
		}
	}
}

// A per-market schedule override must keep a market tradable when the global
// schedule holds (and vice versa).
func TestPerMarketScheduleOverride(t *testing.T) {
	a, b := "binance|BTCUSDT", "binance|ETHUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		a: {Class: core.Crypto, OpenInterestUsd: 1e9},
		b: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 300_000,
	})
	hold := func(time.Time) float64 { return 0 }
	always := func(time.Time) float64 { return 1 }
	mk := func(id string, sched func(time.Time) float64) engine.MarketConfig {
		return engine.MarketConfig{ID: id, MaxNotional: 50_000, Schedule: sched, Ensemble: &signal.Ensemble{
			Members: []signal.Weighted{{Signal: signal.NewMomentum(5, 15), Weight: 1}},
		}}
	}
	eng := engine.New(engine.Config{
		RebalanceFrac: 0.10, MinOrderNotional: 100, Schedule: hold,
	}, []engine.MarketConfig{mk(a, nil), mk(b, always)}, env, exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100_000.0
	for i := 0; i < 40; i++ {
		price += 200
		if err := eng.OnCandle(ctx, candleFor("BTCUSDT", i, price, price-10)); err != nil {
			t.Fatal(err)
		}
		if err := eng.OnCandle(ctx, candleFor("ETHUSDT", i, price, price-10)); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := acct.PositionSize(a); s != 0 {
		t.Fatalf("global hold schedule should block BTC, got %v", s)
	}
	if s, _ := acct.PositionSize(b); math.Abs(s) == 0 {
		t.Fatal("per-market always-schedule should let ETH trade")
	}
}
