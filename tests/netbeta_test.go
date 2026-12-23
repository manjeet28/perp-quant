package tests

import (
	"context"
	"io"
	"log"
	"math"
	"testing"

	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
)

type fixedSig struct{ score float64 }

func (f *fixedSig) Name() string          { return "fixed" }
func (f *fixedSig) Update(_ core.Candle)  {}
func (f *fixedSig) Score() float64        { return f.score }
func (f *fixedSig) Ready() bool           { return true }
func fixedEns(score float64) *signal.Ensemble {
	return &signal.Ensemble{Members: []signal.Weighted{{Signal: &fixedSig{score: score}, Weight: 1}}}
}

// The net-exposure cap blocks increases that worsen |net| beyond the cap,
// while reductions and offsetting trades pass.
func TestNetExposureCap(t *testing.T) {
	a, b := "binance|BTCUSDT", "binance|XRPUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		a: {Class: core.Crypto, OpenInterestUsd: 1e9},
		b: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 90, MaxDrawdownPct: 95,
		BufferPct: 0, MaxPositionNotional: 500_000,
	})
	ensA, ensB := fixedEns(-1), fixedEns(1)
	eng := engine.New(engine.Config{
		RebalanceFrac: 0.05, MinOrderNotional: 100, NetExposureCap: 50_000,
	}, []engine.MarketConfig{
		{ID: a, MaxNotional: 80_000, Ensemble: ensA},
		{ID: b, MaxNotional: 30_000, Ensemble: ensB},
	}, env, exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100.0
	candle := func(sym string, i int) core.Candle {
		base := int64(1_757_500_000_000)
		return core.Candle{
			Provider: "binance", Symbol: sym, Interval: "1m",
			OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
			Open: price, High: price + 0.1, Low: price - 0.1, Close: price, Volume: 1, Final: true,
		}
	}

	// BTC wants -80k: blocked at the cap (net would be -80k > 50k)
	if err := eng.OnCandle(ctx, candle("BTCUSDT", 0)); err != nil {
		t.Fatal(err)
	}
	sa, _ := acct.PositionSize(a)
	if sa != 0 {
		t.Fatalf("short beyond net cap should be blocked entirely, got %v", sa)
	}

	// XRP long +30k passes (net +30k inside cap)
	if err := eng.OnCandle(ctx, candle("XRPUSDT", 1)); err != nil {
		t.Fatal(err)
	}
	sb, _ := acct.PositionSize(b)
	if sb <= 0 {
		t.Fatal("long inside the cap should fill")
	}

	// with +30k long on, BTC -80k short brings net to -50k: exactly at cap, allowed
	if err := eng.OnCandle(ctx, candle("BTCUSDT", 2)); err != nil {
		t.Fatal(err)
	}
	sa, _ = acct.PositionSize(a)
	if sa >= 0 {
		t.Fatalf("offsetting short reaching the cap should fill, got %v", sa)
	}
	net := sa*price + sb*price
	if math.Abs(net) > 50_000*1.01 {
		t.Fatalf("net exposure %v exceeds cap", net)
	}

	// XRP signal dies: the exit must pass even though closing the long
	// worsens |net| beyond the cap
	ensB.Members[0].Signal.(*fixedSig).score = 0
	if err := eng.OnCandle(ctx, candle("XRPUSDT", 3)); err != nil {
		t.Fatal(err)
	}
	if s, _ := acct.PositionSize(b); s != 0 {
		t.Fatalf("exit must never be blocked by the net cap, still %v", s)
	}
}
