package tests

import (
	"math"
	"testing"

	"perpquant/internal/backtest"
	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/walkforward"
)

func TestMakeFoldsNoOverlapAndEmbargo(t *testing.T) {
	folds := walkforward.MakeFolds(10_000, 5000, 1000, 250)
	if len(folds) == 0 {
		t.Fatal("expected folds")
	}
	for i, f := range folds {
		if f.TrainEnd-f.TrainStart != 5000 {
			t.Errorf("fold %d train size %d", i, f.TrainEnd-f.TrainStart)
		}
		if f.TestStart-f.TrainEnd != 250 {
			t.Errorf("fold %d embargo %d", i, f.TestStart-f.TrainEnd)
		}
		if f.TestEnd-f.TestStart != 1000 {
			t.Errorf("fold %d test size %d", i, f.TestEnd-f.TestStart)
		}
		if f.TestEnd > 10_000 {
			t.Errorf("fold %d overruns data", i)
		}
		if i > 0 && f.TestStart != folds[i-1].TestStart+1000 {
			t.Errorf("fold %d does not advance by test size", i)
		}
	}
}

func TestMakeFoldsTooFewBars(t *testing.T) {
	if folds := walkforward.MakeFolds(100, 5000, 1000, 250); len(folds) != 0 {
		t.Fatal("expected no folds on tiny data")
	}
}

func TestIntervalMath(t *testing.T) {
	if backtest.IntervalSeconds("1m") != 60 || backtest.IntervalSeconds("4h") != 14400 || backtest.IntervalSeconds("1d") != 86400 {
		t.Error("interval parse wrong")
	}
	if math.Abs(backtest.BarsPerYear("1h")-8760) > 1e-9 {
		t.Errorf("bars per year 1h: %v", backtest.BarsPerYear("1h"))
	}
	if backtest.IntervalSeconds("bogus") != 0 {
		t.Error("bogus interval must be 0")
	}
}

func TestObjectivePenalizesDDAndTurnover(t *testing.T) {
	obj := walkforward.Objective{DDPenalty: 0.5, TurnoverPenalty: 0.01}
	clean := backtest.Result{NetReturnPct: 2, MaxDDPct: 1, Turnover: 10}
	churny := backtest.Result{NetReturnPct: 2, MaxDDPct: 1, Turnover: 100}
	deep := backtest.Result{NetReturnPct: 2, MaxDDPct: 4, Turnover: 10}
	if !(obj.Score(clean) > obj.Score(churny)) {
		t.Error("higher turnover must score lower")
	}
	if !(obj.Score(clean) > obj.Score(deep)) {
		t.Error("deeper drawdown must score lower")
	}
}

func wfSyntheticCandles(n int) []core.Candle {
	base := int64(1_757_500_000_000)
	out := make([]core.Candle, 0, n)
	for i := 0; i < n; i++ {
		price := 100_000 + 2000*math.Sin(float64(i)/80) + 500*math.Sin(float64(i)/13)
		out = append(out, core.Candle{
			Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
			OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
			Open: price - 5, High: price + 25, Low: price - 25, Close: price, Volume: 10, Final: true,
		})
	}
	return out
}

func TestWalkForwardEndToEnd(t *testing.T) {
	candles := wfSyntheticCandles(3000)
	grid := []walkforward.Params{
		walkforward.LegacyParams(10, 30, 20, 1, 0.25),
		walkforward.LegacyParams(10, 30, 20, 0, 0.25),
		walkforward.LegacyParams(20, 60, 40, 0.5, 0.10),
	}
	report, err := walkforward.Run(candles, walkforward.Config{
		MarketID:     "binance|BTCUSDT",
		Class:        core.Crypto,
		OpenInterest: 1e9,
		Balance:      100_000,
		Risk: risk.Limits{
			StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 5,
			BufferPct: 25, MaxPositionNotional: 20_000,
		},
		MaxNotional:      20_000,
		MinOrderNotional: 100,
		Interval:         "1m",
		TrainBars:        1200,
		TestBars:         400,
		EmbargoBars:      100,
		Grid:             grid,
		Objective:        walkforward.Objective{DDPenalty: 0.5, TurnoverPenalty: 0.01},
		Workers:          2,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFolds := len(walkforward.MakeFolds(3000, 1200, 400, 100))
	if len(report.Folds) != wantFolds {
		t.Fatalf("folds %d want %d", len(report.Folds), wantFolds)
	}
	picks := 0
	for _, n := range report.ParamStability {
		picks += n
	}
	if picks != len(report.Folds) {
		t.Errorf("stability picks %d != folds %d", picks, len(report.Folds))
	}
	for i, f := range report.Folds {
		if f.Test.Bars != 400 {
			t.Errorf("fold %d test bars %d", i, f.Test.Bars)
		}
	}
}

func TestWalkForwardDeterministic(t *testing.T) {
	candles := wfSyntheticCandles(2000)
	cfg := walkforward.Config{
		MarketID: "binance|BTCUSDT", Class: core.Crypto, OpenInterest: 1e9, Balance: 100_000,
		Risk:        risk.Limits{StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 5, BufferPct: 25, MaxPositionNotional: 20_000},
		MaxNotional: 20_000, MinOrderNotional: 100, Interval: "1m",
		TrainBars: 1000, TestBars: 300, EmbargoBars: 50,
		Objective: walkforward.Objective{DDPenalty: 0.5, TurnoverPenalty: 0.01},
		Workers:   4,
	}
	a, err := walkforward.Run(candles, cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := walkforward.Run(candles, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.OOSReturnPct != b.OOSReturnPct || len(a.Folds) != len(b.Folds) {
		t.Fatal("walk-forward must be deterministic across runs despite parallel sweep")
	}
	for i := range a.Folds {
		if a.Folds[i].Best.String() != b.Folds[i].Best.String() {
			t.Fatalf("fold %d picked different params across runs", i)
		}
	}
}

func TestWarmupPreventsColdStartTrades(t *testing.T) {
	candles := wfSyntheticCandles(400)
	p := walkforward.LegacyParams(10, 30, 20, 1, 0.25)
	ensWarm, err := p.Ensemble()
	if err != nil {
		t.Fatal(err)
	}
	warm, err := backtest.Run(wfTestConfig(ensWarm, candles[:100], candles[100:128]))
	if err != nil {
		t.Fatal(err)
	}
	ensCold, err := p.Ensemble()
	if err != nil {
		t.Fatal(err)
	}
	cold, err := backtest.Run(wfTestConfig(ensCold, nil, candles[100:128]))
	if err != nil {
		t.Fatal(err)
	}
	if cold.Fills != 0 {
		t.Errorf("cold start below lookback should not trade, got %d fills", cold.Fills)
	}
	if warm.Fills == 0 {
		t.Error("warmed-up run should be able to trade inside the window")
	}
}

func wfTestConfig(ens *signal.Ensemble, warmup, candles []core.Candle) backtest.Config {
	return backtest.Config{
		Balance:          100_000,
		Risk:             risk.Limits{StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 5, BufferPct: 25, MaxPositionNotional: 20_000},
		RebalanceFrac:    0.25,
		MinOrderNotional: 100,
		Series: []backtest.Series{{
			MarketID: "binance|BTCUSDT", Class: core.Crypto, OpenInterest: 1e9,
			MaxNotional: 20_000, Ensemble: ens, Warmup: warmup, Candles: candles,
		}},
		Interval: "1m",
	}
}
