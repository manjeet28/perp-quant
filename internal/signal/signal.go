package signal

import "perpquant/internal/core"

// Signal turns a candle stream into a directional score in [-1, 1].
type Signal interface {
	Name() string
	Update(c core.Candle)
	Score() float64
	Ready() bool
}

type Weighted struct {
	Signal Signal
	Weight float64
}

type Ensemble struct {
	Members []Weighted
}

func (e *Ensemble) Update(c core.Candle) {
	for _, m := range e.Members {
		m.Signal.Update(c)
	}
}

func (e *Ensemble) Score() float64 {
	total, weight := 0.0, 0.0
	for _, m := range e.Members {
		if !m.Signal.Ready() {
			continue
		}
		total += m.Signal.Score() * m.Weight
		weight += m.Weight
	}
	if weight == 0 {
		return 0
	}
	s := total / weight
	return clamp(s)
}

func (e *Ensemble) Ready() bool {
	for _, m := range e.Members {
		if m.Signal.Ready() {
			return true
		}
	}
	return false
}

func clamp(v float64) float64 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}
