package validate

import (
	"math/rand"

	"perpquant/internal/core"
)

// NullCandles destroys temporal structure by permuting close-to-close returns
// while preserving each bar's intra-bar shape, marginal return distribution,
// timestamps, and volumes. A pipeline that finds alpha here is broken.
func NullCandles(candles []core.Candle, rng *rand.Rand) []core.Candle {
	n := len(candles)
	if n < 3 {
		return append([]core.Candle(nil), candles...)
	}
	perm := rng.Perm(n - 1)
	out := make([]core.Candle, n)
	out[0] = candles[0]
	prevClose := candles[0].Close
	for i := 1; i < n; i++ {
		src := candles[perm[i-1]+1]
		srcPrev := candles[perm[i-1]].Close
		ret := 0.0
		if srcPrev > 0 {
			ret = src.Close/srcPrev - 1
		}
		close := prevClose * (1 + ret)
		scale := 0.0
		if src.Close > 0 {
			scale = close / src.Close
		}
		c := candles[i]
		c.Open = src.Open * scale
		c.High = src.High * scale
		c.Low = src.Low * scale
		c.Close = close
		c.Volume = src.Volume
		out[i] = c
		prevClose = close
	}
	return out
}
