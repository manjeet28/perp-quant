package signal

import (
	"math"

	"perpquant/internal/core"
)

// Filtered applies a conviction deadband: below the threshold the signal is
// flat — the cost-aware trade filter that restores profitability in honest
// ML/momentum studies.
type Filtered struct {
	inner     Signal
	threshold float64
}

func NewFiltered(inner Signal, threshold float64) *Filtered {
	return &Filtered{inner: inner, threshold: threshold}
}

func (f *Filtered) Name() string         { return f.inner.Name() + "-filtered" }
func (f *Filtered) Update(c core.Candle) { f.inner.Update(c) }
func (f *Filtered) Ready() bool          { return f.inner.Ready() }

func (f *Filtered) Score() float64 {
	s := f.inner.Score()
	if math.Abs(s) < f.threshold {
		return 0
	}
	return s
}

// Binary turns a filtered score into bang-bang exposure: full size in the
// signal's direction once conviction clears the threshold — the speedrun
// configuration where realized vol must sit on the target.
type Binary struct {
	inner     Signal
	threshold float64
}

func NewBinary(inner Signal, threshold float64) *Binary {
	return &Binary{inner: inner, threshold: threshold}
}

func (b *Binary) Name() string         { return b.inner.Name() + "-binary" }
func (b *Binary) Update(c core.Candle) { b.inner.Update(c) }
func (b *Binary) Ready() bool          { return b.inner.Ready() }

func (b *Binary) Score() float64 {
	s := b.inner.Score()
	if math.Abs(s) < b.threshold {
		return 0
	}
	if s > 0 {
		return 1
	}
	return -1
}
