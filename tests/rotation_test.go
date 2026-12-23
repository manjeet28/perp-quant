package tests

import (
	"testing"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/rotation"
	"perpquant/internal/sizing"
)

func rotCandle(symbol string, i int, close float64) core.Candle {
	// 2026-09-05 00:00 UTC was a Saturday
	base := int64(1_788_566_400_000)
	return core.Candle{
		Provider: "binance", Symbol: symbol, Interval: "1h",
		OpenTime: base + int64(i)*3_600_000, CloseTime: base + int64(i+1)*3_600_000,
		Open: close, High: close, Low: close, Close: close, Final: true,
	}
}

func TestRankerTopNAndWeekendGate(t *testing.T) {
	r := rotation.New(rotation.Config{LookbackBars: 4, TopN: 2, WeekendOnly: true})
	// SOL rallies hardest, XRP second, DOGE flat, LINK falls
	paths := map[string][]float64{
		"SOLUSDT":  {100, 105, 110, 115, 120},
		"XRPUSDT":  {100, 102, 104, 106, 108},
		"DOGEUSDT": {100, 100, 100, 100, 100},
		"LINKUSDT": {100, 98, 96, 94, 92},
	}
	for sym, closes := range paths {
		for i, px := range closes {
			r.Observe(rotCandle(sym, i, px))
		}
	}
	sat := time.Date(2026, 9, 5, 6, 0, 0, 0, time.UTC)
	mon := time.Date(2026, 9, 7, 6, 0, 0, 0, time.UTC)
	if got := r.Score("binance|SOLUSDT", sat); got != 1 {
		t.Fatalf("SOL weekend score = %v, want 1", got)
	}
	if got := r.Score("binance|XRPUSDT", sat); got != 1 {
		t.Fatalf("XRP weekend score = %v, want 1", got)
	}
	if got := r.Score("binance|DOGEUSDT", sat); got != 0 {
		t.Fatalf("DOGE weekend score = %v, want 0 (rank 3)", got)
	}
	if got := r.Score("binance|SOLUSDT", mon); got != 0 {
		t.Fatalf("SOL Monday score = %v, want 0 (weekend-only)", got)
	}
}

func TestRankerPositiveGateAndReady(t *testing.T) {
	r := rotation.New(rotation.Config{LookbackBars: 4, TopN: 2, RequirePositive: true})
	for i, px := range []float64{100, 98, 96, 94, 92} {
		r.Observe(rotCandle("LINKUSDT", i, px))
	}
	now := time.Date(2026, 9, 5, 6, 0, 0, 0, time.UTC)
	if got := r.Score("binance|LINKUSDT", now); got != 0 {
		t.Fatalf("negative-return top-1 score = %v, want 0 with positive gate", got)
	}
	if r.Ready("binance|ZECUSDT") {
		t.Fatal("unseen market reported ready")
	}
	for i, px := range []float64{100, 101} {
		r.Observe(rotCandle("ZECUSDT", i, px))
	}
	if r.Ready("binance|ZECUSDT") {
		t.Fatal("2 of 5 bars reported ready")
	}
}

func TestRotationMemberRoutesOwnMarket(t *testing.T) {
	r := rotation.New(rotation.Config{LookbackBars: 2, TopN: 1})
	m := &rotation.Member{R: r, Market: "binance|SOLUSDT"}
	for i, px := range []float64{100, 110, 120} {
		m.Update(rotCandle("SOLUSDT", i, px))
	}
	if !m.Ready() {
		t.Fatal("member not ready after full lookback")
	}
	if got := m.Score(); got != 1 {
		t.Fatalf("solo top-1 score = %v, want 1", got)
	}
}

func TestControllerPerMarketTarget(t *testing.T) {
	env := risk.New(risk.Limits{StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6, MaxPositionNotional: 500_000})
	env.Update(time.Now(), 100_000)
	ctrl := sizing.NewController(sizing.Config{CushionMult: 1000, VolBudgetFrac: 0.33, MaxNotional: 500_000, DailyVolTarget: 0.06}, env)
	ctrl.SetVol("binance|BTCUSDT", 0.03)
	ctrl.SetVol("binance|SOLUSDT", 0.05)
	ctrl.SetTarget("binance|SOLUSDT", 0.02)
	if got, want := ctrl.MaxNotional("binance|BTCUSDT"), 0.06*100_000/0.03; got != want {
		t.Fatalf("BTC cap = %v, want %v", got, want)
	}
	if got, want := ctrl.MaxNotional("binance|SOLUSDT"), 0.02*100_000/0.05; got != want {
		t.Fatalf("SOL cap = %v, want %v (per-market target)", got, want)
	}
	ctrl.SetTarget("binance|SOLUSDT", 0)
	if got, want := ctrl.MaxNotional("binance|SOLUSDT"), 0.06*100_000/0.05; got != want {
		t.Fatalf("SOL cap after clearing target = %v, want %v", got, want)
	}
}
