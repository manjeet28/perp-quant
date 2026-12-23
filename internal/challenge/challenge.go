package challenge

import (
	"math"
	"math/rand"
	"sort"
)

type Plan struct {
	Name         string
	TargetPct    float64
	MaxDDPct     float64
	DailyLossPct float64
}

var Plans = []Plan{
	{Name: "Select", TargetPct: 9, MaxDDPct: 3, DailyLossPct: 3},
	{Name: "Prime", TargetPct: 12, MaxDDPct: 5, DailyLossPct: 3},
	{Name: "Signature", TargetPct: 10, MaxDDPct: 6, DailyLossPct: 3},
}

type Params struct {
	SharpeAnnual  float64
	DailyVolPct   float64
	BufferPct     float64
	StopOvershoot float64
	TDof          int
	MaxDays       int
	StepsPerDay   int
	Sims          int
	Seed          int64
}

type Outcome struct {
	PassProb   float64
	BustProb   float64
	Unresolved float64
	MedianDays int
	DailyStops float64
}

// Simulate runs the nested-barrier first-passage problem: equity drifts at the
// strategy's daily edge in intraday steps, each day stops at the buffered
// daily-loss level the moment it is touched (a stopped day never recovers),
// stops execute with overshoot (gap-through-stop), the static MLL floor
// absorbs, and the target on cumulative P&L wins.
func Simulate(plan Plan, p Params) Outcome {
	rng := rand.New(rand.NewSource(p.Seed))
	steps := p.StepsPerDay
	if steps <= 0 {
		steps = 24
	}
	muStep := p.SharpeAnnual / math.Sqrt(365) * p.DailyVolPct / float64(steps)
	volStep := p.DailyVolPct / math.Sqrt(float64(steps))
	stopLevel := plan.DailyLossPct * (1 - p.BufferPct/100)
	target := plan.TargetPct
	mll := -plan.MaxDDPct

	passes, busts := 0, 0
	dailyStops := 0
	var passDays []int
	for s := 0; s < p.Sims; s++ {
		equity := 0.0
		for d := 1; d <= p.MaxDays; d++ {
			dayPnL := 0.0
			for h := 0; h < steps; h++ {
				dayPnL += muStep + volStep*studentT(rng, p.TDof)
				if dayPnL <= -stopLevel {
					dailyStops++
					dayPnL = -stopLevel * (1 + p.StopOvershoot)
					break
				}
			}
			if dayPnL < -plan.DailyLossPct {
				busts++
				break
			}
			equity += dayPnL
			if equity <= mll {
				busts++
				break
			}
			if equity >= target {
				passes++
				passDays = append(passDays, d)
				break
			}
		}
	}
	out := Outcome{
		PassProb:   float64(passes) / float64(p.Sims),
		BustProb:   float64(busts) / float64(p.Sims),
		Unresolved: float64(p.Sims-passes-busts) / float64(p.Sims),
		DailyStops: float64(dailyStops) / float64(p.Sims),
	}
	if len(passDays) > 0 {
		out.MedianDays = median(passDays)
	}
	return out
}

// studentT draws a unit-variance Student-t sample (dof > 2), or a normal when dof <= 0.
func studentT(rng *rand.Rand, dof int) float64 {
	if dof <= 2 {
		return rng.NormFloat64()
	}
	chi2 := 0.0
	for i := 0; i < dof; i++ {
		z := rng.NormFloat64()
		chi2 += z * z
	}
	t := rng.NormFloat64() / math.Sqrt(chi2/float64(dof))
	return t / math.Sqrt(float64(dof)/float64(dof-2))
}

func median(x []int) int {
	if len(x) == 0 {
		return 0
	}
	cp := append([]int(nil), x...)
	sort.Ints(cp)
	return cp[len(cp)/2]
}
