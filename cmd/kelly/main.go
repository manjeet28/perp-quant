package main

import (
	"flag"
	"fmt"
	"log"

	"perpquant/internal/backtest"
	"perpquant/internal/challenge"
	"perpquant/internal/kelly"
)

// kelly turns a measured edge (Sharpe + sample size) into deployable vol
// targets: shrink the Sharpe by evidence quality, then pick eval and funded
// vol via the nested-barrier simulator instead of the Gaussian closed form.
func main() {
	sharpe := flag.Float64("sharpe", 0.87, "measured annualized Sharpe of the strategy, net of costs")
	nBars := flag.Int("bars", 57000, "sample size behind the estimate")
	interval := flag.String("interval", "1h", "bar interval of the sample")
	seOverride := flag.Float64("se", 0, "override the Sharpe standard error (0 = Lo 2002 from bars)")
	planName := flag.String("plan", "Signature", "Select|Prime|Signature")
	beta := flag.Float64("beta", 0.5, "funded constraint: max P(bust within horizon)")
	horizon := flag.Int("horizon", 30, "funded constraint horizon in days")
	bufferKeep := flag.Float64("buffer-keep", 4, "retained funded buffer pct")
	fee := flag.Float64("fee", 72, "eval fee USD (reporting only)")
	balance := flag.Float64("balance", 10000, "account size")
	sims := flag.Int("sims", 20000, "Monte Carlo paths per cell")
	flag.Parse()

	var plan challenge.Plan
	for _, pl := range challenge.Plans {
		if pl.Name == *planName {
			plan = pl
		}
	}
	if plan.Name == "" {
		log.Fatal("unknown plan")
	}

	se := *seOverride
	if se == 0 {
		se = kelly.SharpeSE(*sharpe, *nBars, backtest.BarsPerYear(*interval))
	}
	shrunk := kelly.ShrinkSharpe(*sharpe, se)
	fmt.Printf("edge          SR %.3f  se %.3f  t %.2f  -> shrunken SR %.3f (reliability %.0f%%)\n",
		*sharpe, se, *sharpe/se, shrunk, shrunk / *sharpe * 100)
	fmt.Printf("full Kelly    daily vol %.2f%% (unconstrained Gaussian; barriers will cut this)\n\n",
		kelly.FullKellyDailyVol(shrunk)*100)

	fmt.Printf("eval mode     %s: maximize pass probability at shrunken SR\n", plan.Name)
	bestEvalVol, bestPass := 0.0, -1.0
	var bestEval challenge.Outcome
	for v := 0.25; v <= 7.0; v += 0.25 {
		out := challenge.Simulate(plan, challenge.Params{
			SharpeAnnual: shrunk, DailyVolPct: v, BufferPct: 25, StopOvershoot: 0.2,
			TDof: 4, MaxDays: 365, Sims: *sims, Seed: 3,
		})
		if out.PassProb > bestPass {
			bestPass, bestEvalVol, bestEval = out.PassProb, v, out
		}
	}
	fmt.Printf("  optimal     vol %.2f%%/day: pass %.1f%%  bust %.1f%%  median %dd  (fee at risk $%.0f)\n",
		bestEvalVol, bestEval.PassProb*100, bestEval.BustProb*100, bestEval.MedianDays, *fee)

	fmt.Printf("\nfunded mode   maximize $/funded-day s.t. P(bust within %dd) <= %.0f%%\n", *horizon, *beta*100)
	bestFundedVol, bestGross := 0.0, -1.0
	var bestFunded challenge.FundedOutcome
	var uncon challenge.FundedOutcome
	unconVol := 0.0
	for v := 0.25; v <= 5.0; v += 0.25 {
		out := challenge.SimulateFunded(plan, challenge.LifecycleParams{
			Plan: plan, SharpeAnnual: shrunk, FundedVolPct: v, BufferKeepPct: *bufferKeep,
			Balance: *balance, MinGross: 100, StopBufferPct: 25, StopOvershoot: 0.2,
			TDof: 4, HorizonDays: *horizon, Paths: *sims, Seed: 5,
		})
		if out.GrossPerFundedDay > uncon.GrossPerFundedDay {
			uncon, unconVol = out, v
		}
		if out.BustProb <= *beta && out.GrossPerFundedDay > bestGross {
			bestGross, bestFundedVol, bestFunded = out.GrossPerFundedDay, v, out
		}
	}
	if bestFundedVol == 0 {
		fmt.Printf("  no vol satisfies the constraint; unconstrained best below\n")
		bestFundedVol, bestFunded = unconVol, uncon
	}
	fmt.Printf("  optimal     vol %.2f%%/day: gross $%.0f/funded-day  bust(%dd) %.0f%%  avg life %.0fd  payouts/life %.1f\n",
		bestFundedVol, bestFunded.GrossPerFundedDay, *horizon, bestFunded.BustProb*100, bestFunded.AvgLifeDays, bestFunded.PayoutsPerLife)
	fmt.Printf("  (unconstrained: vol %.2f%% -> $%.0f/funded-day at bust %.0f%%)\n",
		unconVol, uncon.GrossPerFundedDay, uncon.BustProb*100)

	fmt.Println("\ndeploy flags:")
	fmt.Printf("  eval:    -daily-vol-target %.4f\n", bestEvalVol/100)
	fmt.Printf("  funded:  -daily-vol-target %.4f   (retain %.0f%% buffer before payouts)\n", bestFundedVol/100, *bufferKeep)
}
