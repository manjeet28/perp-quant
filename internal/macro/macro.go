package macro

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"perpquant/internal/bias"
	"perpquant/internal/store"
)

// Series is one daily driver: sorted times (ms) and closes.
type Series struct {
	T []int64
	C []float64
}

func LoadSeries(dataDir, provider, coin string) (*Series, error) {
	candles, err := store.ReadCandles(dataDir, provider, coin, "1d")
	if err != nil || len(candles) == 0 {
		return nil, fmt.Errorf("series %s|%s: %v (%d rows)", provider, coin, err, len(candles))
	}
	s := &Series{}
	for _, c := range candles {
		if c.Close > 0 {
			s.T = append(s.T, c.CloseTime)
			s.C = append(s.C, c.Close)
		}
	}
	return s, nil
}

// at returns the last close at or before t, and its index.
func (s *Series) at(tMs int64) (float64, int, bool) {
	i := sort.Search(len(s.T), func(i int) bool { return s.T[i] > tMs })
	if i == 0 {
		return 0, 0, false
	}
	return s.C[i-1], i - 1, true
}

// zChange is the N-day change at t, standardized by the trailing year of
// N-day changes. This is the "driver momentum" unit every rule speaks in.
func (s *Series) zChange(tMs int64, n int) (float64, bool) {
	_, i, ok := s.at(tMs)
	if !ok || i < n+260 {
		return 0, false
	}
	cur := s.C[i] - s.C[i-n]
	var hist []float64
	for k := i - 252; k <= i; k++ {
		hist = append(hist, s.C[k]-s.C[k-n])
	}
	m, sd := meanSD(hist)
	if sd == 0 {
		return 0, false
	}
	return (cur - m) / sd, true
}

// zLevel standardizes the level against the trailing year (for VIX).
func (s *Series) zLevel(tMs int64) (float64, bool) {
	_, i, ok := s.at(tMs)
	if !ok || i < 260 {
		return 0, false
	}
	m, sd := meanSD(s.C[i-252 : i+1])
	if sd == 0 {
		return 0, false
	}
	return (s.C[i] - m) / sd, true
}

// Drivers bundles the loaded macro series.
type Drivers struct {
	DXY, US10Y, US3M, WTI, VIX, SPX *Series
}

func LoadDrivers(dataDir string) (*Drivers, error) {
	d := &Drivers{}
	var err error
	load := func(provider, coin string) *Series {
		if err != nil {
			return nil
		}
		s, e := LoadSeries(dataDir, provider, coin)
		if e != nil {
			err = e
		}
		return s
	}
	d.DXY, d.US10Y, d.US3M = load("ref", "DXY"), load("ref", "US10Y"), load("ref", "US3M")
	d.WTI, d.VIX = load("ref", "WTI"), load("ref", "VIX")
	d.SPX = load("hyperliquid", "xyz:SP500")
	return d, err
}

// State is the z-scored driver snapshot at a time.
type State struct {
	DXY10, Y10d10, Curve10, WTI20, VIXlvl, SPX20 float64
	// Kilian residue: the SIGN of an oil move depends on what drove it.
	// Oil up WITH equities = demand shock (risk-on, bond-bearish);
	// oil up AGAINST equities = supply shock (gold/CHF-bid, equity-bearish).
	OilSupplyShock, OilDemandShock bool
	OK                             bool
}

func (d *Drivers) StateAt(tMs int64) State {
	var st State
	var ok1, ok2, ok3, ok4, ok5, ok6 bool
	st.DXY10, ok1 = d.DXY.zChange(tMs, 10)
	st.Y10d10, ok2 = d.US10Y.zChange(tMs, 10)
	short, ok3 := d.US3M.zChange(tMs, 10)
	st.WTI20, ok4 = d.WTI.zChange(tMs, 20)
	st.VIXlvl, ok5 = d.VIX.zLevel(tMs)
	st.SPX20, ok6 = d.SPX.zChange(tMs, 20)
	if ok2 && ok3 {
		st.Curve10 = st.Y10d10 - short
	}
	if ok4 && ok6 {
		st.OilSupplyShock = st.WTI20 > 0.5 && st.SPX20 < -0.5
		st.OilDemandShock = st.WTI20 > 0.5 && st.SPX20 > 0.5
	}
	st.OK = ok1 && ok2 && ok3 && ok4 && ok5 && ok6
	return st
}

// Rule maps drivers to one instrument's bias score. Signs are economic
// principle, not fitted:
//
//	GOLD/SILVER: fall when yields and the dollar rise (opportunity cost,
//	  denomination); bid when vol/risk stress is elevated.
//	SP500: hurt by rising long yields (discount rate) and elevated VIX.
//	EURUSD: mechanically the other side of dollar strength.
//	USDJPY: carried by US yields and the dollar.
//	WTI (CLUSDT): own-momentum carrier; rising oil is its own regime.
type Rule struct {
	Market string
	Score  func(State) float64
	// Validated = the 25y daily backtest endorsed the rule (see
	// docs/autobias-validation.md). Unvalidated rules ship flat unless
	// explicitly included.
	Validated bool
}

var Rules = []Rule{
	// Gold's daily yield/dollar momentum rule was REFUTED (contemporaneous,
	// 25y grid) and removed. What survives is the narrow Kilian channel:
	// oil rising AGAINST equities = supply shock = gold bid (hit 57.0%
	// full / 62.2% 2020+ on 463 episodes; reduced weight for the serial
	// correlation of shock states).
	{"hyperliquid|xyz:GOLD", func(s State) float64 {
		if s.OilSupplyShock {
			return 0.6
		}
		return 0
	}, true},
	{"hyperliquid|xyz:SILVER", func(s State) float64 { return -0.8*s.Y10d10 - 0.8*s.DXY10 }, false},
	// Marginal (IC +0.04, hit 52.6/57.0%): shipped at reduced weight,
	// with the Kilian supply-shock penalty (validated separately).
	{"hyperliquid|xyz:SP500", func(s State) float64 {
		score := 0.5 * (-0.7*s.Y10d10 - 0.5*s.VIXlvl)
		if s.OilSupplyShock {
			score -= 0.4
		}
		return score
	}, true},
	// Rate-differential proxy, VALIDATED (hit 52.6%/55.6%, IC +.077/+.075):
	// US-yield momentum against the slower foreign leg, same structure as
	// the USDJPY rule.
	{"lighter|EURUSD", func(s State) float64 { return -0.8 * s.Y10d10 }, true},
	// VALIDATED and strengthening (2020+: hit 55.5%, IC +0.131): the
	// post-2020 USDJPY rate-differential regime.
	{"lighter|USDJPY", func(s State) float64 { return 0.8*s.Y10d10 + 0.6*s.DXY10 }, true},
	// Oil own-momentum, demand-shock boosted (Kilian residue). VALIDATED
	// (hit 52.8%/53.2%, +0.23%/+0.58% per 5d in direction).
	{"binance|CLUSDT", func(s State) float64 {
		score := 0.8 * s.WTI20
		if s.OilDemandShock {
			score += 0.3
		}
		return score
	}, true},
}

// Entries converts driver state into bias-book entries. Deadband keeps weak
// reads flat; weight saturates at |score| = 2.
func Entries(st State, now time.Time, deadband float64, ttl time.Duration, includeUnvalidated bool) []bias.Entry {
	if !st.OK {
		return nil
	}
	var out []bias.Entry
	for _, r := range Rules {
		if !r.Validated && !includeUnvalidated {
			continue
		}
		if strings.Contains(r.Market, "#") {
			continue // research-only rule variant, never emitted
		}
		score := r.Score(st)
		e := bias.Entry{
			Market:  r.Market,
			Note:    fmt.Sprintf("autobias score %+.2f (dxy %+.1f y10 %+.1f wti %+.1f vix %+.1f)", score, st.DXY10, st.Y10d10, st.WTI20, st.VIXlvl),
			Expires: now.Add(ttl),
			Weight:  math.Min(1, math.Abs(score)/2),
		}
		if score > deadband {
			e.Dir = 1
		} else if score < -deadband {
			e.Dir = -1
		}
		out = append(out, e)
	}
	return out
}

func meanSD(xs []float64) (float64, float64) {
	m := 0.0
	for _, x := range xs {
		m += x
	}
	m /= float64(len(xs))
	v := 0.0
	for _, x := range xs {
		v += (x - m) * (x - m)
	}
	return m, math.Sqrt(v / float64(len(xs)))
}
