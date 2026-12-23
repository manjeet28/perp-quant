package tests

import (
	"math"
	"testing"

	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/validate"
	"perpquant/internal/walkforward"
)

func TestPoolReturnsAlignsByTimestamp(t *testing.T) {
	times := [][]int64{
		{100, 200, 300, 400},
		{200, 300, 400},
	}
	series := [][]float64{
		{0.01, 0.02, 0.03, 0.04},
		{0.04, -0.01, 0.00},
	}
	pooled := validate.PoolReturns(times, series)
	want := []float64{0.01, 0.03, 0.01, 0.02}
	if len(pooled) != 4 {
		t.Fatalf("length %d want 4 (union of timestamps)", len(pooled))
	}
	for i := range want {
		if math.Abs(pooled[i]-want[i]) > 1e-12 {
			t.Errorf("bar %d: %v want %v", i, pooled[i], want[i])
		}
	}
	if validate.PoolReturns(nil, nil) != nil {
		t.Error("empty input must return nil")
	}
}

func TestPooledSweepRunsAcrossMarkets(t *testing.T) {
	mkCandles := func(seedPhase float64) []core.Candle {
		base := int64(1_757_500_000_000)
		out := make([]core.Candle, 0, 1200)
		for i := 0; i < 1200; i++ {
			price := 1000 + 30*math.Sin(float64(i)/60+seedPhase)
			out = append(out, core.Candle{
				Provider: "binance", Symbol: "AAAUSDT", Interval: "1h",
				OpenTime: base + int64(i)*3_600_000, CloseTime: base + int64(i+1)*3_600_000,
				Open: price, High: price + 5, Low: price - 5, Close: price, Volume: 1, Final: true,
			})
		}
		return out
	}
	a := mkCandles(0)
	b := mkCandles(1.5)
	for i := range b {
		b[i].Symbol = "BBBUSDT"
	}
	markets := []validate.MarketData{
		{MarketID: "binance|AAAUSDT", Class: core.Crypto, OpenInterest: 1e9, Candles: a},
		{MarketID: "binance|BBBUSDT", Class: core.Crypto, OpenInterest: 1e9, Candles: b},
	}
	cfg := walkforward.Config{
		Balance:     100_000,
		Risk:        risk.Limits{StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 5, BufferPct: 25, MaxPositionNotional: 20_000},
		MaxNotional: 20_000, MinOrderNotional: 100, Interval: "1h",
		Grid: []walkforward.Params{
			walkforward.LegacyParams(10, 30, 20, 1, 0.25),
			walkforward.LegacyParams(20, 60, 40, 0, 0.25),
		},
		Objective: walkforward.Objective{DDPenalty: 0.5, TurnoverPenalty: 0.01},
		Workers:   2,
	}
	entries, warm, err := validate.PooledSweep(markets, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 entries, got %d", len(entries))
	}
	if warm <= 0 {
		t.Error("warmup should be positive")
	}
	for i, e := range entries {
		if e.Result.Bars == 0 || len(e.Result.BarReturns) == 0 {
			t.Fatalf("entry %d has no pooled bars", i)
		}
		if e.Result.Bars != entries[0].Result.Bars {
			t.Error("pooled configs must be aligned to the same bar count")
		}
	}
}

func TestBetaAdjustRemovesPassiveExposure(t *testing.T) {
	rng2 := []float64{0.01, -0.02, 0.015, -0.005, 0.03, -0.01, 0.02, -0.015, 0.005, 0.01, -0.02, 0.03}
	half := make([]float64, len(rng2))
	withAlpha := make([]float64, len(rng2))
	for i, r := range rng2 {
		half[i] = 0.5 * r
		withAlpha[i] = r + 0.001
	}
	adj := validate.BetaAdjust(half, rng2)
	for i, v := range adj {
		if math.Abs(v) > 1e-12 {
			t.Fatalf("pure half-beta strategy must adjust to zero, bar %d: %v", i, v)
		}
	}
	adjAlpha := validate.BetaAdjust(withAlpha, rng2)
	for i, v := range adjAlpha {
		if math.Abs(v-0.001) > 1e-12 {
			t.Fatalf("alpha must survive adjustment, bar %d: %v", i, v)
		}
	}
}

func TestMarketReturnsAnchor(t *testing.T) {
	closes := []float64{100, 110, 121, 133.1}
	rets := validate.MarketReturns(closes, 1)
	if len(rets) != 3 {
		t.Fatalf("len %d want 3", len(rets))
	}
	for _, r := range rets {
		if math.Abs(r-0.1) > 1e-12 {
			t.Fatalf("want 10%% returns, got %v", r)
		}
	}
}

func TestVolNormalizeEqualizesRisk(t *testing.T) {
	n := 300
	calm := make([]float64, n)
	wild := make([]float64, n)
	strat := make([]float64, n)
	for i := 0; i < n; i++ {
		sign := 1.0
		if i%2 == 0 {
			sign = -1
		}
		calm[i] = 0.005 * sign
		wild[i] = 0.02 * sign
		strat[i] = 0.01 * sign
	}
	onCalm := validate.VolNormalizeBy(strat, calm)
	onWild := validate.VolNormalizeBy(strat, wild)
	if math.Abs(onCalm[n-1]) <= math.Abs(onWild[n-1]) {
		t.Fatalf("same strategy on calmer market must scale up: %v vs %v", onCalm[n-1], onWild[n-1])
	}
	ratio := math.Abs(onCalm[n-1] / onWild[n-1])
	if ratio < 3.5 || ratio > 4.5 {
		t.Errorf("scale ratio should approx vol ratio 4x, got %v", ratio)
	}
	for i := 0; i < 20; i++ {
		if onCalm[i] != 0 {
			t.Fatal("warmup bars must contribute zero")
		}
	}
}

func TestFilteredSignalDeadband(t *testing.T) {
	inner := signal.NewTSM(10)
	f := signal.NewFiltered(inner, 0.5)
	price := 100.0
	for i := 0; i < 12; i++ {
		price *= 1.001
		f.Update(core.Candle{Provider: "p", Symbol: "s", Interval: "1d",
			OpenTime: int64(i) * 86_400_000, CloseTime: int64(i+1) * 86_400_000,
			Open: price, High: price * 1.001, Low: price * 0.999, Close: price, Volume: 1, Final: true})
	}
	raw := inner.Score()
	if math.Abs(raw) >= 0.5 && f.Score() == 0 {
		t.Fatal("above-threshold score must pass through")
	}
	if math.Abs(raw) < 0.5 && f.Score() != 0 {
		t.Fatalf("below-threshold score must be zeroed, raw %v got %v", raw, f.Score())
	}
}
