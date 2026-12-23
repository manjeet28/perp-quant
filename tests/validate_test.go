package tests

import (
	"math"
	"math/rand"
	"sort"
	"testing"

	"perpquant/internal/core"
	"perpquant/internal/validate"
)

func TestNormInvSanity(t *testing.T) {
	cases := map[float64]float64{0.5: 0, 0.975: 1.959964, 0.025: -1.959964, 0.999: 3.090232}
	for p, want := range cases {
		if got := validate.NormInv(p); math.Abs(got-want) > 1e-4 {
			t.Errorf("NormInv(%v) = %v want %v", p, got, want)
		}
	}
	for _, p := range []float64{0.001, 0.01, 0.3, 0.7, 0.99} {
		if got := validate.NormCDF(validate.NormInv(p)); math.Abs(got-p) > 1e-6 {
			t.Errorf("round trip %v -> %v", p, got)
		}
	}
}

func TestPBODominantConfigIsLow(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	matrix := make([][]float64, 20)
	for c := range matrix {
		matrix[c] = make([]float64, 12)
		for b := range matrix[c] {
			matrix[c][b] = rng.NormFloat64()
			if c == 0 {
				matrix[c][b] += 3
			}
		}
	}
	res, err := validate.PBO(matrix)
	if err != nil {
		t.Fatal(err)
	}
	if res.PBO > 0.05 {
		t.Errorf("dominant config should give near-zero PBO, got %v", res.PBO)
	}
}

func TestPBORandomConfigsNearHalf(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	matrix := make([][]float64, 30)
	for c := range matrix {
		matrix[c] = make([]float64, 12)
		for b := range matrix[c] {
			matrix[c][b] = rng.NormFloat64()
		}
	}
	res, err := validate.PBO(matrix)
	if err != nil {
		t.Fatal(err)
	}
	if res.PBO < 0.3 || res.PBO > 0.75 {
		t.Errorf("pure-noise PBO should be near 0.5, got %v", res.PBO)
	}
}

func TestPBORejectsBadShapes(t *testing.T) {
	if _, err := validate.PBO([][]float64{{1, 2, 3, 4}}); err == nil {
		t.Error("single config must error")
	}
	if _, err := validate.PBO([][]float64{{1, 2, 3}, {1, 2, 3}}); err == nil {
		t.Error("odd block count must error")
	}
}

func TestDSRBehaviour(t *testing.T) {
	if dsr := validate.DeflatedSharpe(0.1, 0, 0, 3, 1000); dsr < 0.99 {
		t.Errorf("strong SR with no trials penalty should approach 1, got %v", dsr)
	}
	low := validate.DeflatedSharpe(0.02, 0.05, 0, 3, 500)
	if low > 0.5 {
		t.Errorf("SR below the noise benchmark must give DSR < 0.5, got %v", low)
	}
	small := validate.ExpectedMaxSharpe(0.001, 10)
	big := validate.ExpectedMaxSharpe(0.001, 1000)
	if !(big > small && small > 0) {
		t.Errorf("noise-max Sharpe must grow with trials: %v vs %v", small, big)
	}
}

func TestBlockSums(t *testing.T) {
	returns := []float64{1, 1, 2, 2, 3, 3, 4, 4}
	got := validate.BlockSums(returns, 4)
	want := []float64{2, 4, 6, 8}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("block %d: %v want %v", i, got[i], want[i])
		}
	}
	if validate.BlockSums([]float64{1}, 4) != nil {
		t.Error("too-short series must return nil")
	}
}

func TestNullCandlesPreservesReturnsDestroysOrder(t *testing.T) {
	candles := wfSyntheticCandles(500)
	rng := rand.New(rand.NewSource(3))
	null := validate.NullCandles(candles, rng)
	if len(null) != len(candles) {
		t.Fatal("length changed")
	}
	real := returnsOf(candles)
	perm := returnsOf(null)
	sort.Float64s(real)
	sort.Float64s(perm)
	for i := range real {
		if math.Abs(real[i]-perm[i]) > 1e-9 {
			t.Fatalf("return multiset changed at %d: %v vs %v", i, real[i], perm[i])
		}
	}
	same := 0
	rr, pr := returnsOf(candles), returnsOf(null)
	for i := range rr {
		if rr[i] == pr[i] {
			same++
		}
	}
	if float64(same)/float64(len(rr)) > 0.2 {
		t.Errorf("order barely shuffled: %d of %d unchanged", same, len(rr))
	}
	for i, c := range null {
		if c.High < c.Close-1e-9 || c.Low > c.Close+1e-9 || c.High < c.Open-1e-9 || c.Low > c.Open+1e-9 {
			t.Fatalf("bar %d has invalid OHLC shape: %+v", i, c)
		}
		if c.OpenTime != candles[i].OpenTime {
			t.Fatal("timestamps must be preserved")
		}
	}
}

func returnsOf(candles []core.Candle) []float64 {
	out := make([]float64, 0, len(candles)-1)
	for i := 1; i < len(candles); i++ {
		out = append(out, candles[i].Close/candles[i-1].Close-1)
	}
	return out
}
