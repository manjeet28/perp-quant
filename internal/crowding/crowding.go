package crowding

import (
	"math"
	"sync"
)

// Tracker scores positioning crowdedness per market from funding z-scores
// and 24h open-interest growth. High carry predicts crashes (BIS WP 1087);
// the score is a RISK gate, never a direction signal. Pre-registered rule:
//
//	|funding z30d| >= 2 and OI +10%/24h -> damp 0.5
//	|funding z30d| >= 3 and OI +20%/24h -> damp 0.25
type Tracker struct {
	mu      sync.Mutex
	funding []float64 // trailing 8h prints, ~30d
	oi      []sample  // trailing 24h+ samples
}

type sample struct {
	t int64
	v float64
}

func New() *Tracker { return &Tracker{} }

func (tr *Tracker) AddFunding(rate float64) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.funding = append(tr.funding, rate)
	if len(tr.funding) > 90 {
		tr.funding = tr.funding[1:]
	}
}

func (tr *Tracker) AddOI(tMs int64, oi float64) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if n := len(tr.oi); n > 0 && tMs <= tr.oi[n-1].t {
		return
	}
	tr.oi = append(tr.oi, sample{t: tMs, v: oi})
	cutoff := tMs - 30*3_600_000
	for len(tr.oi) > 1 && tr.oi[0].t < cutoff {
		tr.oi = tr.oi[1:]
	}
}

// Snapshot returns the funding z-score, 24h OI change fraction, and whether
// each is populated enough to act on.
func (tr *Tracker) Snapshot(nowMs int64) (fundZ float64, doi float64, ready bool) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if len(tr.funding) < 30 {
		return 0, 0, false
	}
	m, sd := meanSD(tr.funding)
	if sd > 0 {
		fundZ = (tr.funding[len(tr.funding)-1] - m) / sd
	}
	target := nowMs - 24*3_600_000
	var base *sample
	for i := range tr.oi {
		if tr.oi[i].t <= target {
			base = &tr.oi[i]
		}
	}
	if base == nil || base.v <= 0 {
		return fundZ, 0, false
	}
	cur := tr.oi[len(tr.oi)-1].v
	return fundZ, cur/base.v - 1, true
}

// Mult applies the pre-registered damp rule.
func Mult(fundZ, doi float64) float64 {
	az := math.Abs(fundZ)
	switch {
	case az >= 3 && doi >= 0.20:
		return 0.25
	case az >= 2 && doi >= 0.10:
		return 0.5
	default:
		return 1
	}
}

func meanSD(xs []float64) (float64, float64) {
	m := 0.0
	for _, x := range xs {
		m += x
	}
	m /= float64(len(xs))
	v := 0.0
	for _, x := range xs {
		v += (x - m) * (x - m)
	}
	return m, math.Sqrt(v / float64(len(xs)))
}
