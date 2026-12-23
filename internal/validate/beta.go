package validate

// BetaAdjust removes the strategy's static exposure to its underlying market:
// residual r_a = r_s - beta * r_m with OLS beta. Timing alpha (including its
// drift) survives; buy-and-hold masquerading as signal does not.
func BetaAdjust(strategy, market []float64) []float64 {
	n := len(strategy)
	if len(market) < n {
		n = len(market)
	}
	if n < 10 {
		return append([]float64(nil), strategy...)
	}
	var meanS, meanM float64
	for i := 0; i < n; i++ {
		meanS += strategy[i]
		meanM += market[i]
	}
	meanS /= float64(n)
	meanM /= float64(n)
	var cov, varM float64
	for i := 0; i < n; i++ {
		cov += (strategy[i] - meanS) * (market[i] - meanM)
		varM += (market[i] - meanM) * (market[i] - meanM)
	}
	if varM == 0 {
		return append([]float64(nil), strategy[:n]...)
	}
	beta := cov / varM
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		out[i] = strategy[i] - beta*market[i]
	}
	return out
}

// MarketReturns builds close-to-close returns for candles[start:], anchored on
// the candle just before start so it aligns 1:1 with a run's BarReturns.
func MarketReturns(closes []float64, start int) []float64 {
	out := make([]float64, 0, len(closes)-start)
	prev := 0.0
	if start > 0 {
		prev = closes[start-1]
	}
	for i := start; i < len(closes); i++ {
		if prev > 0 && closes[i] > 0 {
			out = append(out, closes[i]/prev-1)
		} else {
			out = append(out, 0)
		}
		prev = closes[i]
	}
	return out
}
