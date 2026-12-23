package kelly

import "math"

// SharpeSE is Lo (2002): the standard error of an annualized Sharpe estimated
// from n bars, accounting for the SR's own second-order term.
func SharpeSE(srAnnual float64, nBars int, barsPerYear float64) float64 {
	if nBars < 2 || barsPerYear <= 0 {
		return math.Inf(1)
	}
	srBar := srAnnual / math.Sqrt(barsPerYear)
	return math.Sqrt((1+srBar*srBar/2)/float64(nBars)) * math.Sqrt(barsPerYear)
}

// ShrinkSharpe discounts the Sharpe estimate by its evidence quality
// (Baker-McHale-style shrinkage toward a zero-edge prior): the reliability
// weight t²/(1+t²) sizes to what the data has proven, not the point estimate.
func ShrinkSharpe(srAnnual, se float64) float64 {
	if se <= 0 {
		return srAnnual
	}
	if math.IsInf(se, 1) {
		return 0
	}
	t := srAnnual / se
	return srAnnual * (t * t) / (1 + t*t)
}

// FullKellyDailyVol: for Gaussian daily P&L the growth-optimal daily vol
// target equals the daily Sharpe ratio.
func FullKellyDailyVol(srAnnual float64) float64 {
	return srAnnual / math.Sqrt(365)
}
