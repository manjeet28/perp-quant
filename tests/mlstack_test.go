package tests

import (
	"math"
	"math/rand"
	"path/filepath"
	"testing"
	"time"

	"perpquant/internal/crowding"
	"perpquant/internal/mlgate"
	"perpquant/internal/ofi"
	"perpquant/internal/perf"
	"perpquant/internal/risk"
	"perpquant/internal/sizing"
)

func TestMlgateTrainSeparable(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	features := []string{"a", "b"}
	var X [][]float64
	var y []int
	for i := 0; i < 400; i++ {
		a, b := rng.NormFloat64(), rng.NormFloat64()
		label := 0
		if a+0.5*b+0.3*rng.NormFloat64() > 0 {
			label = 1
		}
		X = append(X, []float64{a, b})
		y = append(y, label)
	}
	m, err := mlgate.Train(features, X, y, 0.01, 2000, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	probs := make([]float64, len(X))
	for i := range X {
		probs[i] = m.Predict(X[i])
	}
	if auc := mlgate.AUC(probs, y); auc < 0.85 {
		t.Fatalf("separable AUC = %.3f, want > 0.85", auc)
	}
	m.SkipBelow, m.HalfBelow = 0.3, 0.6
	if m.Mult(0.2) != 0 || m.Mult(0.5) != 0.5 || m.Mult(0.9) != 1 {
		t.Fatal("threshold mapping broken")
	}
	path := filepath.Join(t.TempDir(), "model.json")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	m2, err := mlgate.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(m2.Predict(X[0])-m.Predict(X[0])) > 1e-12 {
		t.Fatal("save/load roundtrip changed predictions")
	}
}

func TestCrowdingRule(t *testing.T) {
	if crowding.Mult(1.0, 0.5) != 1 {
		t.Fatal("mild funding z must not damp")
	}
	if crowding.Mult(2.5, 0.15) != 0.5 {
		t.Fatal("z>=2 with +10% OI must damp to 0.5")
	}
	if crowding.Mult(-3.5, 0.25) != 0.25 {
		t.Fatal("extreme crowding (either funding sign) must damp to 0.25")
	}
	tr := crowding.New()
	now := time.Now().UnixMilli()
	for i := 0; i < 40; i++ {
		tr.AddFunding(0.0001)
	}
	tr.AddOI(now-25*3_600_000, 100)
	tr.AddOI(now, 125)
	_, doi, ready := tr.Snapshot(now)
	if !ready || math.Abs(doi-0.25) > 1e-9 {
		t.Fatalf("Snapshot doi = %v ready %v, want 0.25 true", doi, ready)
	}
}

func TestControllerDamps(t *testing.T) {
	env := risk.New(risk.Limits{StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6, MaxPositionNotional: 500_000})
	env.Update(time.Now(), 100_000)
	ctrl := sizing.NewController(sizing.Config{CushionMult: 1000, VolBudgetFrac: 0.33, MaxNotional: 500_000, DailyVolTarget: 0.06}, env)
	ctrl.SetVol("m", 0.03)
	base := ctrl.MaxNotional("m")
	ctrl.SetDamp("m", "meta", 0.5)
	ctrl.SetDamp("m", "crowd", 0.5)
	if got := ctrl.MaxNotional("m"); math.Abs(got-base*0.25) > 1e-9 {
		t.Fatalf("stacked damps: got %v want %v", got, base*0.25)
	}
	ctrl.SetDamp("m", "meta", 1)
	if got := ctrl.MaxNotional("m"); math.Abs(got-base*0.5) > 1e-9 {
		t.Fatalf("cleared meta damp: got %v want %v", got, base*0.5)
	}
}

func TestBoundaryImbalanceAndCorr(t *testing.T) {
	base := int64(1_789_200_000_000)
	bars := []ofi.Bar{
		{T: base, BV: 30, SV: 10, PX: 100},
		{T: base + 60_000, BV: 20, SV: 20, PX: 101},
		{T: base + 120_000, BV: 5, SV: 25, PX: 102},
	}
	imb, ok := ofi.BoundaryImbalance(bars, base, 2)
	want := (50.0 - 30.0) / 80.0
	if !ok || math.Abs(imb-want) > 1e-12 {
		t.Fatalf("imbalance = %v ok %v, want %v", imb, ok, want)
	}
	x := []float64{1, 2, 3, 4, 5, 6}
	y := []float64{2, 4, 6, 8, 10, 12}
	if r, _ := ofi.Corr(x, y); math.Abs(r-1) > 1e-12 {
		t.Fatalf("perfect corr = %v", r)
	}
}

func TestRollingSharpe(t *testing.T) {
	var points []perf.Point
	base := int64(1_789_200_000_000)
	eq := 100_000.0
	for i := 0; i < 60*24; i++ {
		eq *= 1.0001
		points = append(points, perf.Point{T: base + int64(i)*3_600_000, Eq: eq})
	}
	s, ret, ok := perf.RollingSharpe(points, 30*24)
	if !ok || s <= 0 || ret <= 0 {
		t.Fatalf("steady climb: sharpe %v ret %v ok %v", s, ret, ok)
	}
}

func TestLiveGateWarmupAndDedupe(t *testing.T) {
	m := &mlgate.Model{
		Features: mlgate.FeatureNames,
		Mean:     make([]float64, len(mlgate.FeatureNames)),
		Std:      ones(len(mlgate.FeatureNames)),
		Weights:  make([]float64, len(mlgate.FeatureNames)),
		Bias:     5, // sigmoid(5) ~ 0.993 -> always full size
	}
	m.SkipBelow, m.HalfBelow = 0.3, 0.6
	g := mlgate.NewLiveGate(m, 24, 0.01)
	base := int64(1_789_200_000_000)
	px := 100.0
	var mult float64
	for i := 0; i < 30; i++ {
		px *= 1.01
		mult, _, _ = g.OnClose(base+int64(i)*3_600_000, px)
	}
	if mult != 1 {
		t.Fatalf("uptrend with permissive model: mult %v, want 1", mult)
	}
	// replayed candle must be a no-op, not a duplicate return
	if mult, _, dir := g.OnClose(base+29*3_600_000, px); mult != 1 || dir != 0 {
		t.Fatalf("replay: mult %v dir %v, want 1 0", mult, dir)
	}
}

func ones(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = 1
	}
	return out
}
