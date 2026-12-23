package main

import (
	"flag"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"perpquant/internal/challenge"
)

func main() {
	sharpe := flag.Float64("sharpe", 1.0, "assumed net annualized Sharpe")
	fee := flag.Float64("fee", 72, "challenge fee USD")
	balance := flag.Float64("balance", 10000, "account size")
	split := flag.Float64("split", 0.8, "profit split to trader")
	minGross := flag.Float64("min-gross", 100, "minimum gross payout")
	planName := flag.String("plan", "Signature", "Select|Prime|Signature|custom")
	target := flag.Float64("target", 0, "custom plan: profit target pct")
	maxDD := flag.Float64("max-dd", 0, "custom plan: static drawdown pct")
	dailyLoss := flag.Float64("daily", 0, "custom plan: daily loss pct")
	paths := flag.Int("paths", 1500, "Monte Carlo paths per cell")
	horizon := flag.Int("horizon", 1095, "days per path")
	seed := flag.Int64("seed", 7, "rng seed")
	overshoot := flag.Float64("overshoot", 0.2, "fraction the daily stop executes worse than the stop level")
	top := flag.Int("top", 12, "rows to print")
	evalVolsCSV := flag.String("eval-vols", "", "override eval vol sweep, comma-separated pct")
	fundedVolsCSV := flag.String("funded-vols", "", "override funded vol sweep")
	buffersCSV := flag.String("buffers", "", "override retained-buffer sweep")
	flag.Parse()

	var plan challenge.Plan
	for _, pl := range challenge.Plans {
		if pl.Name == *planName {
			plan = pl
		}
	}
	if *planName == "custom" {
		plan = challenge.Plan{Name: "custom", TargetPct: *target, MaxDDPct: *maxDD, DailyLossPct: *dailyLoss}
	}
	if plan.Name == "" {
		panic("unknown plan")
	}

	evalVols := parseVols(*evalVolsCSV, []float64{0.5, 0.75, 1.0, 1.5, 2.0, 3.0})
	fundedVols := parseVols(*fundedVolsCSV, []float64{0.25, 0.5, 0.75, 1.0, 1.5, 2.0})
	buffers := parseVols(*buffersCSV, []float64{0.5, 1.0, 2.0, 4.0})

	type cell struct {
		ev, fv, buf float64
		res         challenge.LifecycleResult
	}
	var cells []cell
	for _, ev := range evalVols {
		for _, fv := range fundedVols {
			for _, buf := range buffers {
				res := challenge.SimulateLifecycle(challenge.LifecycleParams{
					Plan: plan, SharpeAnnual: *sharpe,
					EvalVolPct: ev, FundedVolPct: fv, BufferKeepPct: buf,
					FeeUSD: *fee, Balance: *balance, Split: *split, MinGross: *minGross,
					StopBufferPct: 25, StopOvershoot: *overshoot, TDof: 4,
					HorizonDays: *horizon, Paths: *paths, Seed: *seed,
				})
				cells = append(cells, cell{ev, fv, buf, res})
			}
		}
	}
	sort.Slice(cells, func(i, k int) bool { return cells[i].res.NetPerYear > cells[k].res.NetPerYear })

	fmt.Printf("lifecycle EV  %s %.0f  sharpe=%.2f  fee=$%.0f  split=%.0f%%  (%d paths x %dd per cell)\n",
		plan.Name, *balance, *sharpe, *fee, *split*100, *paths, *horizon)
	fmt.Printf("%-8s %-8s %-8s | %10s %10s %8s %9s %9s %8s %8s\n",
		"evalVol", "fundVol", "buffer", "net$/yr", "payout/yr", "fees/yr", "passes/yr", "passRate", "evalD", "fundD")
	for i, c := range cells {
		if i >= *top {
			break
		}
		fmt.Printf("%-8.2f %-8.2f %-8.1f | %10.0f %10.0f %8.0f %9.1f %8.0f%% %8.0f %8.0f\n",
			c.ev, c.fv, c.buf, c.res.NetPerYear, c.res.PayoutPerYear, c.res.FeesPerYear,
			c.res.PassesPerYear, c.res.PassRate*100, c.res.AvgEvalDays, c.res.AvgFundedDays)
	}
	worst := cells[len(cells)-1]
	fmt.Printf("\nworst cell    ev=%.2f fv=%.2f buf=%.1f: net %+.0f $/yr\n", worst.ev, worst.fv, worst.buf, worst.res.NetPerYear)
	best := cells[0]
	if best.res.AvgFundedDays > 0 {
		perFundedDay := best.res.PayoutPerYear / 365 * (365 / (best.res.PassesPerYear*best.res.AvgFundedDays/365*365 + 1e-9)) // guard
		_ = perFundedDay
		fundedDaysPerYear := best.res.PassesPerYear * best.res.AvgFundedDays
		fmt.Printf("best cell     net $%.0f/slot-yr = $%.2f/calendar-day; while funded: $%.0f payout per funded-day (%.0f funded days/yr)\n",
			best.res.NetPerYear, best.res.NetPerYear/365, best.res.PayoutPerYear/math.Max(fundedDaysPerYear, 1), fundedDaysPerYear)
	}
}

func parseVols(csv string, def []float64) []float64 {
	if csv == "" {
		return def
	}
	var out []float64
	for _, p := range strings.Split(csv, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err == nil && v > 0 {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}
