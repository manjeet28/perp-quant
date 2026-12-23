package tests

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"perpquant/internal/challenge"
	"perpquant/internal/core"
	"perpquant/internal/kelly"
	"perpquant/internal/risk"
	"perpquant/internal/sizing"
	"perpquant/internal/vol"
)

func TestDailyRV(t *testing.T) {
	base := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	var candles []core.Candle
	price := 100.0
	for i := 0; i < 48; i++ {
		price *= 1.01
		candles = append(candles, core.Candle{
			Provider: "p", Symbol: "s", Interval: "1h",
			OpenTime: base + int64(i)*3_600_000, CloseTime: base + int64(i+1)*3_600_000,
			Close: price, Final: true,
		})
	}
	points := vol.DailyRV(candles, 12)
	if len(points) != 2 {
		t.Fatalf("expected 2 days, got %d", len(points))
	}
	lo, hi := 0.01*math.Sqrt(22), 0.01*math.Sqrt(24)
	for _, pt := range points {
		if pt.Vol < lo-1e-9 || pt.Vol > hi+1e-9 {
			t.Errorf("daily vol %v outside [%v, %v] for 22-24 hourly 1%% returns", pt.Vol, lo, hi)
		}
	}
}

func TestHARFitTracksPersistentVol(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	n := 400
	vols := make([]float64, n)
	v := 0.02
	for i := 0; i < n; i++ {
		v = 0.002 + 0.9*v + 0.002*rng.Float64()
		vols[i] = v
	}
	model, err := vol.FitHAR(vols)
	if err != nil {
		t.Fatal(err)
	}
	forecast := model.Forecast(vols)
	last := vols[n-1]
	if math.Abs(forecast-last)/last > 0.5 {
		t.Errorf("persistent-vol forecast %v too far from current %v", forecast, last)
	}
	if model.Bd <= 0 {
		t.Errorf("daily coefficient should be positive on persistent vol, got %v", model.Bd)
	}
}

func TestEWMADailyScaling(t *testing.T) {
	e := vol.NewEWMA(0.9, 24)
	for i := 0; i < 200; i++ {
		e.Update(0.01)
	}
	want := 0.01 * math.Sqrt(24)
	if math.Abs(e.Daily()-want) > 1e-9 {
		t.Errorf("daily vol %v want %v", e.Daily(), want)
	}
}

func TestSizingControllerCushionAndVol(t *testing.T) {
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 5,
		BufferPct: 0, MaxPositionNotional: 1e9,
	})
	env.Update(time.Now(), 100_000)
	ctrl := sizing.NewController(sizing.Config{CushionMult: 4, VolBudgetFrac: 0.33, MaxNotional: 50_000}, env)

	if got := ctrl.MaxNotional("m"); got != 12_000 {
		t.Errorf("cushion cap: got %v want 12000 (4 x 3000 daily room)", got)
	}
	ctrl.SetVol("m", 0.5)
	want := 0.33 * 3000 / 0.5
	if got := ctrl.MaxNotional("m"); math.Abs(got-want) > 1e-9 {
		t.Errorf("vol cap: got %v want %v", got, want)
	}
	ctrl.SetVol("m", 0.0001)
	if got := ctrl.MaxNotional("m"); got != 12_000 {
		t.Errorf("tiny vol should fall back to cushion cap, got %v", got)
	}
	env.Update(time.Now(), 96_900)
	if got := ctrl.MaxNotional("m"); got != 0 {
		t.Errorf("negative cushion must give 0, got %v", got)
	}
}

func TestChallengeMonotonicInSharpe(t *testing.T) {
	plan := challenge.Plans[2]
	base := challenge.Params{DailyVolPct: 1, BufferPct: 25, StopOvershoot: 0.2, TDof: 4, MaxDays: 365, Sims: 4000, Seed: 9}
	p0 := base
	p0.SharpeAnnual = 0
	p2 := base
	p2.SharpeAnnual = 2
	low := challenge.Simulate(plan, p0)
	high := challenge.Simulate(plan, p2)
	if high.PassProb <= low.PassProb {
		t.Errorf("pass prob must rise with Sharpe: %v vs %v", low.PassProb, high.PassProb)
	}
	if low.PassProb+low.BustProb+low.Unresolved < 0.999 {
		t.Error("outcome probabilities must sum to 1")
	}
}

func TestChallengeRiskIsSinglePeakedish(t *testing.T) {
	plan := challenge.Plans[2]
	pass := func(volPct float64) float64 {
		return challenge.Simulate(plan, challenge.Params{
			SharpeAnnual: 1, DailyVolPct: volPct, BufferPct: 25,
			StopOvershoot: 0.2, TDof: 4, MaxDays: 365, Sims: 6000, Seed: 11,
		}).PassProb
	}
	tiny, mid := pass(0.05), pass(1.0)
	if mid <= tiny {
		t.Errorf("moderate risk must beat near-zero risk at this horizon: %v vs %v", tiny, mid)
	}
}

func TestEngineDailyPauseResumesNextDay(t *testing.T) {
	// covered by construction in engine: crash flattens, next NY day trades again
	env := risk.New(risk.Limits{StartingBalance: 100_000, DailyLossPct: 3, MaxDrawdownPct: 50, BufferPct: 25, MaxPositionNotional: 1e9})
	ny, _ := time.LoadLocation("America/New_York")
	day1 := time.Date(2026, 9, 10, 12, 0, 0, 0, ny)
	env.Update(day1, 100_000)
	env.Update(day1.Add(time.Hour), 97_700)
	if !env.DailyStopped() {
		t.Fatal("should be daily-stopped inside buffer")
	}
	if env.MLLStopped() {
		t.Fatal("mll should not be stopped with 50% allowance")
	}
	day2 := time.Date(2026, 9, 11, 0, 5, 0, 0, ny)
	env.Update(day2, 97_700)
	if env.DailyStopped() {
		t.Error("new day re-anchors the floor; should not be stopped")
	}
}

func TestLifecycleEconomics(t *testing.T) {
	base := challenge.LifecycleParams{
		Plan: challenge.Plans[2], FeeUSD: 72, Balance: 10_000, Split: 0.8, MinGross: 100,
		StopBufferPct: 25, StopOvershoot: 0.2, TDof: 4,
		EvalVolPct: 3, FundedVolPct: 2, BufferKeepPct: 4,
		HorizonDays: 730, Paths: 400, Seed: 21,
	}
	withEdge := base
	withEdge.SharpeAnnual = 1.5
	noEdge := base
	noEdge.SharpeAnnual = 0
	rich := challenge.SimulateLifecycle(withEdge)
	flat := challenge.SimulateLifecycle(noEdge)
	if rich.NetPerYear <= flat.NetPerYear {
		t.Errorf("edge must increase EV: %v vs %v", rich.NetPerYear, flat.NetPerYear)
	}
	if rich.PassRate <= flat.PassRate {
		t.Errorf("edge must increase pass rate: %v vs %v", rich.PassRate, flat.PassRate)
	}
	calm := base
	calm.SharpeAnnual = 1
	calm.FundedVolPct = 0.5
	wild := base
	wild.SharpeAnnual = 1
	wild.FundedVolPct = 2
	if challenge.SimulateLifecycle(calm).AvgFundedDays <= challenge.SimulateLifecycle(wild).AvgFundedDays {
		t.Error("lower funded vol must survive longer")
	}
}

func TestStopPrice(t *testing.T) {
	if p := sizing.StopPrice(0.1, 100_000, 300); math.Abs(p-97_000) > 1e-9 {
		t.Errorf("long stop: got %v want 97000", p)
	}
	if p := sizing.StopPrice(-0.1, 100_000, 300); math.Abs(p-103_000) > 1e-9 {
		t.Errorf("short stop: got %v want 103000", p)
	}
	if sizing.StopPrice(0, 100_000, 300) != 0 || sizing.StopPrice(0.1, 100_000, 0) != 0 {
		t.Error("flat or zero budget must give 0")
	}
	if sizing.StopPrice(1, 100, 200) != 0 {
		t.Error("stop below zero price must give 0")
	}
}

func TestStopBudget(t *testing.T) {
	env := risk.New(risk.Limits{
		StartingBalance: 10_000, DailyLossPct: 3, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 1e9,
	})
	env.Update(time.Now(), 10_000)
	want := 300.0 - 300*0.25
	if got := env.StopBudget(); math.Abs(got-want) > 1e-9 {
		t.Errorf("fresh budget %v want %v (daily binds)", got, want)
	}
	env.Update(time.Now(), 9_500)
	if got := env.StopBudget(); got != 0 {
		t.Errorf("below buffered stop must give 0, got %v", got)
	}
}

func TestDailyVolTargetSizing(t *testing.T) {
	env := risk.New(risk.Limits{
		StartingBalance: 10_000, DailyLossPct: 4, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 1e9,
	})
	env.Update(time.Now(), 10_000)
	ctrl := sizing.NewController(sizing.Config{
		CushionMult: 100, VolBudgetFrac: 0.33, MaxNotional: 100_000, DailyVolTarget: 0.03,
	}, env)
	ctrl.SetVol("m", 0.025)
	want := 0.03 * 10_000 / 0.025
	if got := ctrl.MaxNotional("m"); math.Abs(got-want) > 1e-9 {
		t.Errorf("vol-target notional %v want %v", got, want)
	}
	env.Update(time.Now(), 9_700)
	if got := ctrl.MaxNotional("m"); got >= want {
		t.Error("cushion must still cap the vol-target mode after losses")
	}
}

func TestKellyShrinkage(t *testing.T) {
	if got := kelly.ShrinkSharpe(1.0, 0); got != 1.0 {
		t.Errorf("zero se must not shrink, got %v", got)
	}
	half := kelly.ShrinkSharpe(1.0, 1.0)
	if math.Abs(half-0.5) > 1e-9 {
		t.Errorf("t=1 must halve the estimate, got %v", half)
	}
	strong := kelly.ShrinkSharpe(1.0, 0.1)
	weak := kelly.ShrinkSharpe(1.0, 0.8)
	if !(strong > weak && strong > 0.98) {
		t.Errorf("shrinkage must fall with evidence: %v vs %v", strong, weak)
	}
	se := kelly.SharpeSE(1.0, 57000, 8760)
	if se < 0.3 || se > 0.5 {
		t.Errorf("Lo se for 6.5y hourly should be ~0.39, got %v", se)
	}
	seSmall := kelly.SharpeSE(1.0, 1000, 8760)
	if seSmall <= se {
		t.Error("smaller sample must give larger se")
	}
	if v := kelly.FullKellyDailyVol(1.0); math.Abs(v-1/math.Sqrt(365)) > 1e-12 {
		t.Errorf("full Kelly vol must equal daily Sharpe, got %v", v)
	}
}

func TestSimulateFundedConstraintBehavior(t *testing.T) {
	plan := challenge.Plans[2]
	base := challenge.LifecycleParams{
		Plan: plan, SharpeAnnual: 1, BufferKeepPct: 4, Balance: 10_000, MinGross: 100,
		StopBufferPct: 25, StopOvershoot: 0.2, TDof: 4, HorizonDays: 30, Paths: 3000, Seed: 13,
	}
	calm := base
	calm.FundedVolPct = 0.5
	wild := base
	wild.FundedVolPct = 3
	c := challenge.SimulateFunded(plan, calm)
	w := challenge.SimulateFunded(plan, wild)
	if w.BustProb <= c.BustProb {
		t.Errorf("higher vol must bust more within horizon: %v vs %v", c.BustProb, w.BustProb)
	}
	if c.AvgLifeDays <= w.AvgLifeDays {
		t.Errorf("lower vol must live longer: %v vs %v", c.AvgLifeDays, w.AvgLifeDays)
	}
	if w.GrossPerFundedDay <= c.GrossPerFundedDay {
		t.Errorf("higher vol should extract more per funded day: %v vs %v", c.GrossPerFundedDay, w.GrossPerFundedDay)
	}
}

func TestProfitRatchet(t *testing.T) {
	if sizing.RatchetLock(1500, 2000, 1500) != 0 {
		t.Error("below trigger must not lock")
	}
	if got := sizing.RatchetLock(2000, 2000, 1500); math.Abs(got-500) > 1e-9 {
		t.Errorf("at trigger must lock trigger-trail: %v", got)
	}
	if got := sizing.RatchetLock(4000, 2000, 1500); math.Abs(got-2500) > 1e-9 {
		t.Errorf("trailing lock: %v want 2500", got)
	}
	short := sizing.LockStopPrice(-3.766, 76963, 500)
	if short >= 76963 || math.Abs((76963-short)*3.766-500) > 1 {
		t.Errorf("short lock stop wrong: %v", short)
	}
	long := sizing.LockStopPrice(3.766, 76963, 500)
	if long <= 76963 {
		t.Errorf("long lock stop must be above entry: %v", long)
	}
	if sizing.TighterStop(-1, 77731, short) != short {
		t.Error("short: lower stop is tighter")
	}
	if sizing.TighterStop(1, 76000, long) != long {
		t.Error("long: higher stop is tighter")
	}
	if sizing.TighterStop(-1, 0, short) != short || sizing.TighterStop(-1, short, 0) != short {
		t.Error("zero means unset")
	}
}
