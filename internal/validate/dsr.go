package validate

import "math"

const eulerGamma = 0.5772156649015329

func SharpeNonAnnual(returns []float64) float64 {
	mean, sd, _, _ := Moments(returns)
	if sd == 0 {
		return 0
	}
	return mean / sd
}

// ExpectedMaxSharpe is the expected best Sharpe among nTrials of pure noise
// whose Sharpe estimates have the given cross-trial variance.
func ExpectedMaxSharpe(srVariance float64, nTrials int) float64 {
	if nTrials < 2 || srVariance <= 0 {
		return 0
	}
	n := float64(nTrials)
	return math.Sqrt(srVariance) * ((1-eulerGamma)*NormInv(1-1/n) + eulerGamma*NormInv(1-1/(n*math.E)))
}

// DeflatedSharpe (Bailey & López de Prado): probability the observed
// non-annualized Sharpe exceeds the noise benchmark sr0, adjusted for
// sample length, skewness, and kurtosis.
func DeflatedSharpe(sr, sr0, skew, kurt float64, nObs int) float64 {
	if nObs < 3 {
		return 0
	}
	denom := 1 - skew*sr + (kurt-1)/4*sr*sr
	if denom <= 0 {
		return 0
	}
	z := (sr - sr0) * math.Sqrt(float64(nObs-1)) / math.Sqrt(denom)
	return NormCDF(z)
}
