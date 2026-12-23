package main

import (
	"flag"
	"fmt"

	"perpquant/internal/challenge"
)

func main() {
	sharpe := flag.Float64("sharpe", 1.0, "assumed annualized Sharpe of the strategy, net of costs")
	buffer := flag.Float64("buffer", 25, "engine safety buffer pct (stop before the daily floor)")
	overshoot := flag.Float64("overshoot", 0.2, "fraction the daily stop executes worse than the stop level")
	tdof := flag.Int("t-dof", 4, "Student-t degrees of freedom for daily returns (<=2 = normal)")
	maxDays := flag.Int("max-days", 365, "simulation horizon in days")
	sims := flag.Int("sims", 20000, "Monte Carlo paths per cell")
	seed := flag.Int64("seed", 1, "rng seed")
	flag.Parse()

	vols := []float64{0.25, 0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 2.5, 3.0}
	fmt.Printf("challenge first-passage: sharpe=%.2f  t-dof=%d  buffer=%.0f%%  overshoot=%.0f%%  sims=%d  horizon=%dd\n",
		*sharpe, *tdof, *buffer, *overshoot*100, *sims, *maxDays)
	fmt.Println("cells: pass% / bust% / median days to pass")

	for _, plan := range challenge.Plans {
		fmt.Printf("\n%-10s target %.0f%%  maxDD %.0f%%  daily %.0f%%\n", plan.Name, plan.TargetPct, plan.MaxDDPct, plan.DailyLossPct)
		bestVol, bestPass := 0.0, -1.0
		for _, v := range vols {
			out := challenge.Simulate(plan, challenge.Params{
				SharpeAnnual: *sharpe, DailyVolPct: v, BufferPct: *buffer,
				StopOvershoot: *overshoot, TDof: *tdof, MaxDays: *maxDays,
				Sims: *sims, Seed: *seed,
			})
			marker := ""
			if out.PassProb > bestPass {
				bestPass, bestVol = out.PassProb, v
			}
			fmt.Printf("  vol %4.2f%%/day: pass %5.1f%%  bust %5.1f%%  unresolved %5.1f%%  median %3dd  dailystops/path %.2f%s\n",
				v, out.PassProb*100, out.BustProb*100, out.Unresolved*100, out.MedianDays, out.DailyStops, marker)
		}
		fmt.Printf("  -> optimal daily vol target: %.2f%% (pass %.1f%%)\n", bestVol, bestPass*100)
	}
}
