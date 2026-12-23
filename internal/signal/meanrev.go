package signal

import (
	"math"

	"perpquant/internal/core"
)

// MeanRev is a placeholder z-score reversion signal, not a claimed edge.
type MeanRev struct {
	n      int
	window []float64
}

func NewMeanRev(n int) *MeanRev {
	return &MeanRev{n: n}
}

func (m *MeanRev) Name() string { return "meanrev" }

func (m *MeanRev) Update(c core.Candle) {
	if !c.Final {
		return
	}
	m.window = append(m.window, c.Close)
	if len(m.window) > m.n {
		m.window = m.window[1:]
	}
}

func (m *MeanRev) Ready() bool { return len(m.window) >= m.n }

func (m *MeanRev) Score() float64 {
	n := len(m.window)
	if n < 2 {
		return 0
	}
	mean := 0.0
	for _, v := range m.window {
		mean += v
	}
	mean /= float64(n)
	variance := 0.0
	for _, v := range m.window {
		variance += (v - mean) * (v - mean)
	}
	sd := math.Sqrt(variance / float64(n-1))
	if sd == 0 {
		return 0
	}
	z := (m.window[n-1] - mean) / sd
	return clamp(-z / 2)
}
