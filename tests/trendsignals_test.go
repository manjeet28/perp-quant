package tests

import (
	"context"
	"testing"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/signal"
)

func bar(i int, close, high, low float64) core.Candle {
	base := int64(1_757_500_000_000)
	return core.Candle{
		Provider: "p", Symbol: "s", Interval: "1d",
		OpenTime: base + int64(i)*86_400_000, CloseTime: base + int64(i+1)*86_400_000,
		Open: close, High: high, Low: low, Close: close, Volume: 1, Final: true,
	}
}

func TestTSMDirectionAndClamp(t *testing.T) {
	up := signal.NewTSM(10)
	price := 100.0
	for i := 0; i < 12; i++ {
		price *= 1.02
		up.Update(bar(i, price, price+1, price-1))
	}
	if !up.Ready() || up.Score() <= 0.5 {
		t.Errorf("steady uptrend should give strong positive score, got %v", up.Score())
	}
	if up.Score() > 1 {
		t.Errorf("score must be clamped, got %v", up.Score())
	}
	down := signal.NewTSM(10)
	price = 100.0
	for i := 0; i < 12; i++ {
		price *= 0.98
		down.Update(bar(i, price, price+1, price-1))
	}
	if down.Score() >= -0.5 {
		t.Errorf("steady downtrend should give strong negative score, got %v", down.Score())
	}
}

func TestDonchianEntryAndExit(t *testing.T) {
	d := signal.NewDonchian(10, 5)
	for i := 0; i < 12; i++ {
		d.Update(bar(i, 100, 101, 99))
	}
	if !d.Ready() || d.Score() != 0 {
		t.Fatalf("flat range should be flat, got %v", d.Score())
	}
	d.Update(bar(12, 105, 105, 100))
	if d.Score() != 1 {
		t.Fatal("close above prior 10-bar high must go long")
	}
	for i := 13; i < 16; i++ {
		d.Update(bar(i, 104, 105, 103))
	}
	if d.Score() != 1 {
		t.Fatal("holding above the exit low must stay long")
	}
	d.Update(bar(16, 95, 96, 94))
	if d.Score() != 0 {
		t.Fatal("close below prior 5-bar low must exit")
	}
}

func TestSpecBuildAndString(t *testing.T) {
	spec := signal.Spec{
		{Kind: "tsm", A: 14, Weight: 0.5},
		{Kind: "donchian", A: 20, B: 10, Weight: 0.5},
	}
	ens, err := spec.Build()
	if err != nil {
		t.Fatal(err)
	}
	if len(ens.Members) != 2 {
		t.Fatalf("want 2 members, got %d", len(ens.Members))
	}
	if spec.MaxLookback() != 20 {
		t.Errorf("lookback %d want 20", spec.MaxLookback())
	}
	if _, err := (signal.Spec{{Kind: "nope", A: 1, Weight: 1}}).Build(); err == nil {
		t.Error("unknown kind must error")
	}
	if (signal.Spec{}).String() != "" {
		t.Error("empty spec string")
	}
}

func TestEngineScheduleBlocksNewTrades(t *testing.T) {
	// schedule of 0 must hold (no new exposure), not flatten
	blocked := 0
	sched := func(ts time.Time) float64 {
		blocked++
		return 0
	}
	env := testEnv()
	ens := trendUp()
	market := "p|s"
	exec := &noopExec{}
	eng := engine.New(engine.Config{RebalanceFrac: 0.05, MinOrderNotional: 10, Schedule: sched},
		[]engine.MarketConfig{{ID: market, MaxNotional: 10_000, Ensemble: ens}}, env, exec)
	price := 100.0
	for i := 0; i < 60; i++ {
		price *= 1.01
		if err := eng.OnCandle(context.Background(), bar(i, price, price+1, price-1)); err != nil {
			t.Fatal(err)
		}
	}
	if blocked == 0 {
		t.Fatal("schedule was never consulted")
	}
	if exec.trades != 0 {
		t.Fatalf("schedule 0 must block all new trades, got %d", exec.trades)
	}
}

type noopExec struct{ trades int }

func (n *noopExec) Position(string) (float64, float64) { return 0, 0 }
func (n *noopExec) Equity(map[string]float64) float64  { return 100_000 }
func (n *noopExec) Trade(context.Context, string, core.Side, float64, float64) error {
	n.trades++
	return nil
}
func (n *noopExec) Flatten(context.Context, string, float64) error { return nil }

func TestBinarySignalBangBang(t *testing.T) {
	inner := signal.NewTSM(10)
	b := signal.NewBinary(inner, 0.25)
	price := 100.0
	for i := 0; i < 12; i++ {
		price *= 1.02
		b.Update(bar(i, price, price*1.001, price*0.999))
	}
	raw := inner.Score()
	got := b.Score()
	switch {
	case raw >= 0.25 && got != 1:
		t.Fatalf("above threshold must be +1, raw %v got %v", raw, got)
	case raw <= -0.25 && got != -1:
		t.Fatalf("below -threshold must be -1, raw %v got %v", raw, got)
	case raw > -0.25 && raw < 0.25 && got != 0:
		t.Fatalf("inside deadband must be 0, raw %v got %v", raw, got)
	}
	if got != 0 && got != 1 && got != -1 {
		t.Fatalf("binary score must be in {-1,0,1}, got %v", got)
	}
}
