package challenge

import (
	"math"
	"math/rand"
)

type LifecycleParams struct {
	Plan          Plan
	SharpeAnnual  float64
	EvalVolPct    float64
	FundedVolPct  float64
	BufferKeepPct float64
	FeeUSD        float64
	Balance       float64
	Split         float64
	MinGross      float64
	StopBufferPct float64
	StopOvershoot float64
	TDof          int
	StepsPerDay   int
	HorizonDays   int
	Paths         int
	Seed          int64
}

type LifecycleResult struct {
	NetPerYear     float64
	PayoutPerYear  float64
	FeesPerYear    float64
	PassesPerYear  float64
	PassRate       float64
	AvgEvalDays    float64
	AvgFundedDays  float64
	PayoutsPerLife float64
}

// SimulateLifecycle plays the full prop cycle — buy eval, speedrun it, extract
// from the funded account until it busts, repeat — and reports the economics
// per account slot per year. This is the objective that matters: EV per unit
// time, not pass probability per attempt.
func SimulateLifecycle(p LifecycleParams) LifecycleResult {
	rng := rand.New(rand.NewSource(p.Seed))
	steps := p.StepsPerDay
	if steps <= 0 {
		steps = 24
	}
	var totalPayout, totalFees float64
	var passes, attempts, evalDays, fundedDays, payoutCount, fundedLives int

	for path := 0; path < p.Paths; path++ {
		day := 0
		for day < p.HorizonDays {
			// evaluation attempts until one passes
			passed := false
			for day < p.HorizonDays && !passed {
				totalFees += p.FeeUSD
				attempts++
				pass, d := p.runEval(rng, steps, p.HorizonDays-day)
				day += d
				evalDays += d
				if pass {
					passes++
					passed = true
				}
			}
			if !passed {
				break
			}
			// funded extraction until bust or horizon
			fundedLives++
			gross, d, nPayouts := p.runFunded(rng, steps, p.HorizonDays-day)
			totalPayout += gross
			day += d
			fundedDays += d
			payoutCount += nPayouts
		}
	}
	pathYears := float64(p.Paths) * float64(p.HorizonDays) / 365
	res := LifecycleResult{
		NetPerYear:    (totalPayout*p.Split - totalFees) / pathYears,
		PayoutPerYear: totalPayout * p.Split / pathYears,
		FeesPerYear:   totalFees / pathYears,
		PassesPerYear: float64(passes) / pathYears,
	}
	if attempts > 0 {
		res.PassRate = float64(passes) / float64(attempts)
		res.AvgEvalDays = float64(evalDays) / float64(attempts)
	}
	if fundedLives > 0 {
		res.AvgFundedDays = float64(fundedDays) / float64(fundedLives)
		res.PayoutsPerLife = float64(payoutCount) / float64(fundedLives)
	}
	return res
}

type FundedOutcome struct {
	GrossPerFundedDay float64
	BustProb          float64
	AvgLifeDays       float64
	PayoutsPerLife    float64
}

// SimulateFunded plays only the funded-extraction phase: fresh account per
// path, run to bust or horizon.
func SimulateFunded(plan Plan, p LifecycleParams) FundedOutcome {
	rng := rand.New(rand.NewSource(p.Seed))
	steps := p.StepsPerDay
	if steps <= 0 {
		steps = 24
	}
	var gross float64
	var days, payouts, busts int
	for path := 0; path < p.Paths; path++ {
		g, d, n := p.runFunded(rng, steps, p.HorizonDays)
		gross += g
		days += d
		payouts += n
		if d < p.HorizonDays {
			busts++
		}
	}
	out := FundedOutcome{
		BustProb:       float64(busts) / float64(p.Paths),
		AvgLifeDays:    float64(days) / float64(p.Paths),
		PayoutsPerLife: float64(payouts) / float64(p.Paths),
	}
	if days > 0 {
		out.GrossPerFundedDay = gross / float64(days)
	}
	return out
}

func (p LifecycleParams) runEval(rng *rand.Rand, steps, maxDays int) (bool, int) {
	muStep := p.SharpeAnnual / math.Sqrt(365) * p.EvalVolPct / float64(steps)
	volStep := p.EvalVolPct / math.Sqrt(float64(steps))
	stopLevel := p.Plan.DailyLossPct * (1 - p.StopBufferPct/100)
	equity := 0.0
	for d := 1; d <= maxDays; d++ {
		dayPnL := p.runDay(rng, steps, muStep, volStep, stopLevel)
		if dayPnL < -p.Plan.DailyLossPct {
			return false, d
		}
		equity += dayPnL
		if equity <= -p.Plan.MaxDDPct {
			return false, d
		}
		if equity >= p.Plan.TargetPct {
			return true, d
		}
	}
	return false, maxDays
}

func (p LifecycleParams) runFunded(rng *rand.Rand, steps, maxDays int) (float64, int, int) {
	muStep := p.SharpeAnnual / math.Sqrt(365) * p.FundedVolPct / float64(steps)
	volStep := p.FundedVolPct / math.Sqrt(float64(steps))
	stopLevel := p.Plan.DailyLossPct * (1 - p.StopBufferPct/100)
	equity := p.Balance
	floor := p.Balance * (1 - p.Plan.MaxDDPct/100)
	locked := false
	buffer := p.Balance * p.BufferKeepPct / 100
	grossTotal := 0.0
	payouts := 0
	for d := 1; d <= maxDays; d++ {
		dayPnL := p.runDay(rng, steps, muStep, volStep, stopLevel) / 100 * p.Balance
		if dayPnL < -p.Plan.DailyLossPct/100*p.Balance {
			return grossTotal, d, payouts
		}
		equity += dayPnL
		if locked {
			if equity < p.Balance {
				return grossTotal, d, payouts
			}
		} else if equity <= floor {
			return grossTotal, d, payouts
		}
		if gross := equity - p.Balance - buffer; gross >= p.MinGross {
			grossTotal += gross
			equity -= gross
			payouts++
			locked = true
		}
	}
	return grossTotal, maxDays, payouts
}

func (p LifecycleParams) runDay(rng *rand.Rand, steps int, muStep, volStep, stopLevel float64) float64 {
	dayPnL := 0.0
	for h := 0; h < steps; h++ {
		dayPnL += muStep + volStep*studentT(rng, p.TDof)
		if dayPnL <= -stopLevel {
			return -stopLevel * (1 + p.StopOvershoot)
		}
	}
	return dayPnL
}
