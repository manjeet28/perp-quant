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

func syntheticCandles(n int) []core.Candle {
	base := int64(1_757_500_000_000)
	out := make([]core.Candle, 0, n)
	price := 100_000.0
	for i := 0; i < n; i++ {
		drift := 40 * math.Sin(float64(i)/50)
		price = 100_000 + drift*50
		out = append(out, core.Candle{
			Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
			OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
			Open: price - 5, High: price + 20, Low: price - 20, Close: price, Volume: 10, Final: true,
		})
	}
	return out
}

func testEnv() *risk.Envelope {
	return risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 5,
		BufferPct: 25, MaxPositionNotional: 20_000,
	})
}

func testEnsemble() *signal.Ensemble {
	return &signal.Ensemble{Members: []signal.Weighted{
		{Signal: signal.NewMomentum(10, 30), Weight: 0.5},
		{Signal: signal.NewMeanRev(20), Weight: 0.5},
	}}
}

func TestEngineRunsAndRespectsCap(t *testing.T) {
	market := "binance|BTCUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		market: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	eng := engine.New(engine.Config{RebalanceFrac: 0.10, MinOrderNotional: 100},
		[]engine.MarketConfig{{ID: market, MaxNotional: 20_000, Ensemble: testEnsemble()}}, testEnv(), exec)
	eng.Log = log.New(io.Discard, "", 0)

	ctx := context.Background()
	for _, c := range syntheticCandles(600) {
		if err := eng.OnCandle(ctx, c); err != nil {
			t.Fatal(err)
		}
		size, _ := acct.PositionSize(market)
		if notional := math.Abs(size) * c.Close; notional > 20_000*1.01 {
			t.Fatalf("notional cap violated: %v", notional)
		}
	}
	if len(acct.Fills) == 0 {
		t.Fatal("expected the ensemble to trade on oscillating prices")
	}
	if eng.Stopped() {
		t.Fatal("gentle synthetic series should not trip the risk stop")
	}
}

func TestEngineStopsAfterCrash(t *testing.T) {
	market := "binance|BTCUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		market: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	ens := &signal.Ensemble{Members: []signal.Weighted{
		{Signal: signal.NewMomentum(5, 15), Weight: 1},
	}}
	eng := engine.New(engine.Config{RebalanceFrac: 0.05, MinOrderNotional: 100},
		[]engine.MarketConfig{{ID: market, MaxNotional: 20_000, Ensemble: ens}}, testEnv(), exec)
	eng.Log = log.New(io.Discard, "", 0)

	ctx := context.Background()
	base := int64(1_757_500_000_000)
	price := 100_000.0
	for i := 0; i < 400; i++ {
		if i < 60 {
			price += 100
		} else {
			price -= 400
		}
		c := core.Candle{
			Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
			OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
			Open: price, High: price + 10, Low: price - 10, Close: price, Volume: 5, Final: true,
		}
		if err := eng.OnCandle(ctx, c); err != nil {
			t.Fatal(err)
		}
		if eng.Stopped() {
			size, _ := acct.PositionSize(market)
			if size != 0 {
				t.Fatal("risk stop must flatten")
			}
			return
		}
	}
	eq := acct.Equity(map[string]float64{market: price})
	if eq < 97_000 {
		t.Fatalf("equity %v fell through the daily floor without a stop", eq)
	}
}

func TestEngineMultiMarketGrossCap(t *testing.T) {
	btc, eth := "binance|BTCUSDT", "binance|ETHUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		btc: {Class: core.Crypto, OpenInterestUsd: 1e9},
		eth: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	eng := engine.New(engine.Config{RebalanceFrac: 0.10, MinOrderNotional: 100, MaxGrossNotional: 15_000},
		[]engine.MarketConfig{
			{ID: btc, MaxNotional: 12_000, Ensemble: trendUp()},
			{ID: eth, MaxNotional: 12_000, Ensemble: trendUp()},
		}, testEnv(), exec)
	eng.Log = log.New(io.Discard, "", 0)

	ctx := context.Background()
	base := int64(1_757_500_000_000)
	for i := 0; i < 200; i++ {
		bp := 100_000.0 + float64(i)*80
		ep := 4_000.0 + float64(i)*3
		for sym, p := range map[string]float64{"BTCUSDT": bp, "ETHUSDT": ep} {
			c := core.Candle{
				Provider: "binance", Symbol: sym, Interval: "1m",
				OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
				Open: p, High: p + 10, Low: p - 10, Close: p, Volume: 5, Final: true,
			}
			if err := eng.OnCandle(ctx, c); err != nil {
				t.Fatal(err)
			}
		}
		bs, _ := acct.PositionSize(btc)
		es, _ := acct.PositionSize(eth)
		gross := math.Abs(bs)*bp + math.Abs(es)*ep
		if gross > 15_000*1.02 {
			t.Fatalf("gross cap violated at bar %d: %.2f", i, gross)
		}
	}
	bs, _ := acct.PositionSize(btc)
	es, _ := acct.PositionSize(eth)
	if bs == 0 && es == 0 {
		t.Fatal("expected at least one market to carry a position in an uptrend")
	}
}

func trendUp() *signal.Ensemble {
	return &signal.Ensemble{Members: []signal.Weighted{
		{Signal: signal.NewMomentum(5, 15), Weight: 1},
	}}
}

func TestRiskTickStopsWithoutCandle(t *testing.T) {
	market := "binance|BTCUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		market: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	eng := engine.New(engine.Config{RebalanceFrac: 0.10, MinOrderNotional: 100},
		[]engine.MarketConfig{{ID: market, MaxNotional: 20_000, Ensemble: trendUp()}}, testEnv(), exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100_000.0
	for i := 0; i < 60; i++ {
		price += 100
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
	}
	size, _ := acct.PositionSize(market)
	if size == 0 {
		t.Fatal("expected a long position in the uptrend")
	}
	acct.Balance -= 6000
	budget, err := eng.RiskTick(ctx, time.UnixMilli(syntheticCandleAt(61, price).CloseTime))
	if err != nil {
		t.Fatal(err)
	}
	if budget != 0 {
		t.Errorf("post-crash budget must be 0, got %v", budget)
	}
	if !eng.Stopped() {
		t.Error("mll breach via risk tick must stop permanently")
	}
	size, _ = acct.PositionSize(market)
	if size != 0 {
		t.Error("risk tick must flatten")
	}
}

func syntheticCandleAt(i int, price float64) core.Candle {
	base := int64(1_757_500_000_000)
	return core.Candle{
		Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
		OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
		Open: price, High: price + 10, Low: price - 10, Close: price, Volume: 1, Final: true,
	}
}

func TestEmulatedStopsAndRatchet(t *testing.T) {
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
	size, entry := acct.PositionSize(market)
	if size <= 0 {
		t.Fatal("expected long position")
	}
	for i := 40; i < 43; i++ {
		price += 800
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
	}
	size, entry = acct.PositionSize(market)
	if size <= 0 {
		t.Fatal("still long expected")
	}
	unreal := (price - entry) * size
	if unreal < 2000 {
		t.Skipf("run-up too small for ratchet test: %v", unreal)
	}
	crash := core.Candle{
		Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
		OpenTime: syntheticCandleAt(43, price).OpenTime, CloseTime: syntheticCandleAt(43, price).CloseTime,
		Open: price, High: price, Low: entry - 1000, Close: entry - 500, Volume: 1, Final: true,
	}
	if err := eng.OnCandle(ctx, crash); err != nil {
		t.Fatal(err)
	}
	if s2, _ := acct.PositionSize(market); s2 != 0 {
		t.Fatalf("crash through lock must flatten, still %v", s2)
	}
	realized := 0.0
	for _, f := range acct.Fills {
		realized += f.Realized
	}
	if realized < 400 {
		t.Errorf("ratchet should have locked meaningful profit, realized total %v", realized)
	}
}
