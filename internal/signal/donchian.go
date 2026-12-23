package signal

import "perpquant/internal/core"

// Donchian is the long-only MAX-rule breakout: long on a close above the
// prior entryN-bar high, flat on a close below the prior exitN-bar low.
type Donchian struct {
	entryN, exitN int
	highs, lows   []float64
	long          bool
}

func NewDonchian(entryN, exitN int) *Donchian {
	return &Donchian{entryN: entryN, exitN: exitN}
}

func (d *Donchian) Name() string { return "donchian" }

func (d *Donchian) Update(c core.Candle) {
	if !c.Final {
		return
	}
	if len(d.highs) >= d.entryN {
		entryHigh := maxOf(d.highs[len(d.highs)-d.entryN:])
		exitLow := minOf(d.lows[len(d.lows)-min(d.exitN, len(d.lows)):])
		if !d.long && c.Close > entryHigh {
			d.long = true
		} else if d.long && c.Close < exitLow {
			d.long = false
		}
	}
	d.highs = append(d.highs, c.High)
	d.lows = append(d.lows, c.Low)
	if len(d.highs) > d.entryN {
		d.highs = d.highs[1:]
	}
	if len(d.lows) > d.entryN {
		d.lows = d.lows[1:]
	}
}

func (d *Donchian) Ready() bool { return len(d.highs) >= d.entryN }

func (d *Donchian) Score() float64 {
	if d.long {
		return 1
	}
	return 0
}

func maxOf(x []float64) float64 {
	m := x[0]
	for _, v := range x[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

func minOf(x []float64) float64 {
	m := x[0]
	for _, v := range x[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
