package signal

import (
	"math"

	"perpquant/internal/core"
)

// Momentum is a placeholder dual-EMA trend signal, not a claimed edge.
type Momentum struct {
	fastN, slowN int
	fast, slow   float64
	atr          float64
	prevClose    float64
	seen         int
}

func NewMomentum(fastN, slowN int) *Momentum {
	return &Momentum{fastN: fastN, slowN: slowN}
}

func (m *Momentum) Name() string { return "momentum" }

func (m *Momentum) Update(c core.Candle) {
	if !c.Final {
		return
	}
	m.seen++
	if m.seen == 1 {
		m.fast, m.slow, m.prevClose = c.Close, c.Close, c.Close
		m.atr = c.High - c.Low
		return
	}
	tr := math.Max(c.High-c.Low, math.Max(math.Abs(c.High-m.prevClose), math.Abs(c.Low-m.prevClose)))
	m.atr += (tr - m.atr) * 2 / float64(m.slowN+1)
	m.fast += (c.Close - m.fast) * 2 / float64(m.fastN+1)
	m.slow += (c.Close - m.slow) * 2 / float64(m.slowN+1)
	m.prevClose = c.Close
}

func (m *Momentum) Ready() bool { return m.seen >= m.slowN }

func (m *Momentum) Score() float64 {
	if m.atr <= 0 {
		return 0
	}
	return clamp((m.fast - m.slow) / m.atr)
}
