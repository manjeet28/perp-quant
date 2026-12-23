package signal

import (
	"math"

	"perpquant/internal/core"
)

// TSM scores N-bar time-series momentum as a t-stat-like normalized return.
type TSM struct {
	n      int
	closes []float64
}

func NewTSM(n int) *TSM {
	return &TSM{n: n}
}

func (t *TSM) Name() string { return "tsm" }

func (t *TSM) Update(c core.Candle) {
	if !c.Final {
		return
	}
	t.closes = append(t.closes, c.Close)
	if len(t.closes) > t.n+1 {
		t.closes = t.closes[1:]
	}
}

func (t *TSM) Ready() bool { return len(t.closes) >= t.n+1 }

func (t *TSM) Score() float64 {
	n := len(t.closes)
	if n < t.n+1 || t.closes[0] <= 0 {
		return 0
	}
	total := t.closes[n-1]/t.closes[0] - 1
	variance := 0.0
	count := 0
	for i := 1; i < n; i++ {
		if t.closes[i-1] <= 0 {
			continue
		}
		r := t.closes[i]/t.closes[i-1] - 1
		variance += r * r
		count++
	}
	if count == 0 || variance == 0 {
		return 0
	}
	sd := math.Sqrt(variance / float64(count) * float64(t.n))
	if sd == 0 {
		return 0
	}
	return clamp(total / (2 * sd))
}
