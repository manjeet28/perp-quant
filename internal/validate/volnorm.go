package validate

import "math"

// VolNormalizeBy scales strategy returns by the inverse trailing vol of the
// underlying market (EWMA, strictly lagged), so pooled markets contribute
// equal risk — the vol-scaled construction from the TSM literature. Warmup
// bars contribute zero.
func VolNormalizeBy(strategy, market []float64) []float64 {
	const (
		target = 0.01
		lambda = 0.97
		warmup = 20
	)
	n := len(strategy)
	if len(market) < n {
		n = len(market)
	}
	out := make([]float64, n)
	variance := 0.0
	for i := 0; i < n; i++ {
		if i >= warmup && variance > 0 {
			scale := target / math.Sqrt(variance)
			if scale > 10 {
				scale = 10
			} else if scale < 0.1 {
				scale = 0.1
			}
			out[i] = strategy[i] * scale
		}
		sq := market[i] * market[i]
		if i == 0 {
			variance = sq
		} else {
			variance = lambda*variance + (1-lambda)*sq
		}
	}
	return out
}
