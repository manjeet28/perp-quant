package ofi

import "math"

// Bar is one minute of aggregated trade-tape order flow (capture's ofi1m).
type Bar struct {
	T  int64   `json:"t"`
	BV float64 `json:"bv"`
	SV float64 `json:"sv"`
	BN int     `json:"bn"`
	SN int     `json:"sn"`
	PX float64 `json:"px"`
}

// BoundaryImbalance returns the signed volume imbalance over the first
// openMinutes minutes at a boundary: (buy-sell)/(buy+sell). The quarter-hour
// literature keys off exactly this window (arXiv 2607.09426).
func BoundaryImbalance(bars []Bar, boundaryMs int64, openMinutes int) (float64, bool) {
	bv, sv := 0.0, 0.0
	found := false
	end := boundaryMs + int64(openMinutes)*60_000
	for _, b := range bars {
		if b.T >= boundaryMs && b.T < end {
			bv += b.BV
			sv += b.SV
			found = true
		}
		if b.T >= end {
			break
		}
	}
	if !found || bv+sv <= 0 {
		return 0, false
	}
	return (bv - sv) / (bv + sv), true
}

// PriceAt returns the px of the first bar at or after t.
func PriceAt(bars []Bar, t int64) (float64, bool) {
	for _, b := range bars {
		if b.T >= t {
			if b.PX > 0 {
				return b.PX, true
			}
			return 0, false
		}
	}
	return 0, false
}

// Corr is the Pearson correlation with its t-statistic.
func Corr(x, y []float64) (r, t float64) {
	n := float64(len(x))
	if n < 3 {
		return 0, 0
	}
	mx, my := mean(x), mean(y)
	var sxy, sxx, syy float64
	for i := range x {
		dx, dy := x[i]-mx, y[i]-my
		sxy += dx * dy
		sxx += dx * dx
		syy += dy * dy
	}
	if sxx <= 0 || syy <= 0 {
		return 0, 0
	}
	r = sxy / math.Sqrt(sxx*syy)
	if r*r >= 1 {
		return r, math.Inf(1)
	}
	return r, r * math.Sqrt((n-2)/(1-r*r))
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}
