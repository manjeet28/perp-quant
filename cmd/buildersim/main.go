package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"perpquant/internal/risk"
)

// buildersim measures pass probability and payout extraction on MyFundedFutures
// Builder geometry, which inverts the MFP static-MLL account in two ways: the
// max loss limit trails end-of-day equity highs until it locks $100 above
// start, and the daily loss limit pauses the session instead of killing the
// account. Barriers are enforced by the same risk.Envelope the live loop reads,
// not by a private copy. Trade outcomes are R-multiples, either parametric
// (-win/-rr) or bootstrapped from a realised sample (-bootstrap).
func main() {
	balance := flag.Float64("balance", 50_000, "account size")
	target := flag.Float64("target", 3_000, "evaluation profit target")
	mll := flag.Float64("mll", 2_000, "max loss limit")
	lock := flag.Float64("lock", 100, "trailing floor freezes this far above start")
	dll := flag.Float64("dll", 1_000, "daily loss limit (soft pause)")
	win := flag.Float64("win", 0.50, "win rate")
	rr := flag.Float64("rr", 1.5, "reward:risk")
	cost := flag.Float64("cost", 8, "commission+slippage per round turn")
	tpd := flag.Int("trades-per-day", 6, "max trades per session")
	riskA := flag.Float64("risk", 300, "dollar risk per trade while the floor still trails")
	riskB := flag.Float64("risk-locked", 0, "dollar risk per trade once the floor locks (0 = same)")
	maxDays := flag.Int("max-days", 60, "abandon an attempt after this many sessions")
	runs := flag.Int("runs", 40_000, "monte carlo paths")
	seed := flag.Int64("seed", 1, "rng seed")
	sweep := flag.String("sweep", "", "comma-separated riskA:riskB pairs, e.g. 100:400,200:400")
	boot := flag.String("bootstrap", "", "file of realised R-multiples, one per line (overrides -win/-rr)")
	null := flag.Bool("null", true, "also report the zero-edge baseline at this R:R")
	funded := flag.Bool("funded", false, "sim-funded mode: payout cycles toward the live account")
	withdraw := flag.Float64("withdraw", 2_000, "funded: withdrawal per payout cycle")
	buffer := flag.Float64("buffer", 2_100, "funded: profit that must stay in the account")
	payouts := flag.Int("payouts", 5, "funded: payouts required to reach the live account")
	minDays := flag.Int("min-days", 2, "funded: qualifying days per payout cycle")
	consist := flag.Float64("consistency", 0.5, "funded: largest day as a share of cycle profit")
	split := flag.Float64("split", 0.80, "funded: trader profit share")
	staticMLL := flag.Bool("static-mll", false, "fixed MLL floor instead of EOD-trailing")
	hardDLL := flag.Bool("hard-dll", false, "daily loss limit breaches the account instead of pausing the session")
	flag.Parse()

	p := params{
		balance: *balance, target: *target, mll: *mll, lock: *lock, dll: *dll,
		win: *win, rr: *rr, cost: *cost, tpd: *tpd,
		riskA: *riskA, riskB: *riskB, maxDays: *maxDays,
		withdraw: *withdraw, buffer: *buffer, payouts: *payouts,
		minDays: *minDays, consist: *consist, split: *split,
		staticMLL: *staticMLL, hardDLL: *hardDLL,
	}
	if p.riskB <= 0 {
		p.riskB = p.riskA
	}
	if *boot != "" {
		rs, err := loadR(*boot)
		if err != nil {
			log.Fatal(err)
		}
		p.boot = rs
		fmt.Printf("bootstrap: %d realised R-multiples, mean %+.3fR\n", len(rs), mean(rs))
	}

	mllDesc := fmt.Sprintf("MLL %.0f trailing, locks at %.0f", p.mll, p.balance+p.lock)
	if p.staticMLL {
		mllDesc = fmt.Sprintf("MLL %.0f fixed at %.0f", p.mll, p.balance-p.mll)
	}
	dllDesc := "soft pause"
	if p.hardDLL {
		dllDesc = "hard breach"
	}
	fmt.Printf("start %.0f target %.0f | %s | DLL %.0f %s\n", p.balance, p.target, mllDesc, p.dll, dllDesc)
	if !p.staticMLL {
		fmt.Printf("lock pivot: a session must close at %.0f before the floor freezes\n", p.balance+p.mll+p.lock)
	}
	fmt.Println()

	if *funded {
		reportFunded(p, *runs, *seed)
		return
	}
	pairs := [][2]float64{{p.riskA, p.riskB}}
	if *sweep != "" {
		pairs = nil
		for _, tok := range strings.Split(*sweep, ",") {
			a, b, ok := strings.Cut(strings.TrimSpace(tok), ":")
			if !ok {
				log.Fatalf("bad -sweep pair %q, want riskA:riskB", tok)
			}
			av, err1 := strconv.ParseFloat(a, 64)
			bv, err2 := strconv.ParseFloat(b, 64)
			if err1 != nil || err2 != nil {
				log.Fatalf("bad -sweep pair %q", tok)
			}
			pairs = append(pairs, [2]float64{av, bv})
		}
	}
	cols := []struct {
		name string
		win  float64
		on   bool
	}{
		{"as configured", p.win, true},
		{"zero edge", 1 / (1 + p.rr), *null && p.boot == nil},
	}
	fmt.Printf("%9s %9s", "risk", "locked")
	for _, c := range cols {
		if c.on {
			fmt.Printf("%24s", c.name)
		}
	}
	fmt.Println()
	for _, pr := range pairs {
		fmt.Printf("%9.0f %9.0f", pr[0], pr[1])
		for _, c := range cols {
			if !c.on {
				continue
			}
			q := p
			q.riskA, q.riskB, q.win = pr[0], pr[1], c.win
			r := evalStats(q, *runs, *seed)
			if p.staticMLL {
				fmt.Printf("   %5.1f%% %4.0fd %13s", 100*r.pass, r.medDays, "-")
				continue
			}
			fmt.Printf("   %5.1f%% %4.0fd %6.0f%%earlyP", 100*r.pass, r.medDays, 100*r.earlyDeath)
		}
		fmt.Println()
	}
	fmt.Println("\nearlyP = share of failures that happen before the floor locks")
}

type params struct {
	balance, target, mll, lock, dll  float64
	win, rr, cost                    float64
	tpd, maxDays                     int
	riskA, riskB                     float64
	boot                             []float64
	withdraw, buffer, consist, split float64
	payouts, minDays                 int
	staticMLL, hardDLL               bool
}

func (p params) env() *risk.Envelope {
	return risk.New(risk.Limits{
		StartingBalance: p.balance,
		DailyLossPct:    100 * p.dll / p.balance,
		MaxDrawdownPct:  100 * p.mll / p.balance,
		BufferPct:       0,
		TrailingMLL:     !p.staticMLL,
		MLLLockAbove:    p.lock,
		DailySoftPause:  !p.hardDLL,
	})
}

// draw returns one trade's R-multiple.
func (p params) draw(rng *rand.Rand) float64 {
	if len(p.boot) > 0 {
		return p.boot[rng.Intn(len(p.boot))]
	}
	if rng.Float64() < p.win {
		return p.rr
	}
	return -1
}

var base = time.Date(2026, 1, 5, 17, 0, 0, 0, time.UTC)

// session trades one day, returning equity after the session closes. It stops
// on the soft pause, on a per-day profit cap, or when the caller's stop fires.
func (p params) session(env *risk.Envelope, t time.Time, eq, r, dayCap float64, rng *rand.Rand,
	stop func(float64) bool) (float64, time.Time, bool) {
	start := eq
	for k := 0; k < p.tpd; k++ {
		eq += p.draw(rng)*r - p.cost
		env.Update(t, eq)
		if env.Breached() || env.MLLStopped() {
			return eq, t, true
		}
		if stop != nil && stop(eq) {
			return eq, t, false
		}
		if eq <= env.DailyFloor() {
			break
		}
		if dayCap > 0 && eq-start >= dayCap {
			break
		}
		t = t.Add(time.Minute)
	}
	return eq, t, false
}

type evalResult struct {
	pass, earlyDeath, medDays float64
}

func evalStats(p params, runs int, seed int64) evalResult {
	rng := rand.New(rand.NewSource(seed))
	passes, fails, early := 0, 0, 0
	var days []float64
	for i := 0; i < runs; i++ {
		ok, d, beforeLock := runEval(p, rng)
		if ok {
			passes++
			days = append(days, float64(d))
		} else {
			fails++
			if beforeLock {
				early++
			}
		}
	}
	sort.Float64s(days)
	med := 0.0
	if len(days) > 0 {
		med = days[len(days)/2]
	}
	r := evalResult{pass: float64(passes) / float64(runs), medDays: med}
	if fails > 0 {
		r.earlyDeath = float64(early) / float64(fails)
	}
	return r
}

func runEval(p params, rng *rand.Rand) (bool, int, bool) {
	eq := p.balance
	env := p.env()
	t := base
	env.Update(t, eq)
	goal := p.balance + p.target
	for day := 1; day <= p.maxDays; day++ {
		r := p.riskA
		if env.MLLLocked() {
			r = p.riskB
		}
		var hit bool
		eq, t, hit = p.session(env, t, eq, r, 0, rng, func(e float64) bool { return e >= goal })
		if hit {
			return false, day, !env.MLLLocked()
		}
		if eq >= goal {
			return true, day, false
		}
		t = nextDay(t)
		env.Update(t, eq)
	}
	return false, p.maxDays, !env.MLLLocked()
}

func reportFunded(p params, runs int, seed int64) {
	rng := rand.New(rand.NewSource(seed))
	live, totalPaid, totalDays := 0, 0.0, 0.0
	for i := 0; i < runs; i++ {
		paid, _, d, l := runFunded(p, rng)
		totalPaid += paid
		totalDays += float64(d)
		if l {
			live++
		}
	}
	fmt.Printf("sim-funded: withdraw %.0f/cycle, buffer %.0f, %d payouts to live, %.0f%% consistency\n",
		p.withdraw, p.buffer, p.payouts, 100*p.consist)
	fmt.Printf("reach LIVE %.1f%% | mean cash to trader %.0f | mean sessions %.0f\n",
		100*float64(live)/float64(runs), totalPaid/float64(runs), totalDays/float64(runs))
}

func runFunded(p params, rng *rand.Rand) (float64, int, int, bool) {
	eq := p.balance
	env := p.env()
	t := base
	env.Update(t, eq)
	paid, done := 0.0, 0
	cycleStart := eq
	var cycleDays []float64
	for day := 1; day <= p.maxDays; day++ {
		r := p.riskA
		if env.MLLLocked() {
			r = p.riskB
		}
		start := eq
		var hit bool
		eq, t, hit = p.session(env, t, eq, r, p.withdraw*p.consist, rng, nil)
		if hit {
			return paid, done, day, false
		}
		if d := eq - start; d > 0 {
			cycleDays = append(cycleDays, d)
		}
		need := cycleStart + p.withdraw
		if done == 0 {
			need = p.balance + p.buffer + p.withdraw
		}
		if eq >= need && len(cycleDays) >= p.minDays && consistent(cycleDays, p.consist) {
			eq -= p.withdraw
			paid += p.split * p.withdraw
			done++
			cycleStart = eq
			cycleDays = nil
			if done >= p.payouts {
				return paid, done, day, true
			}
		}
		t = nextDay(t)
		env.Update(t, eq)
	}
	return paid, done, p.maxDays, false
}

// consistent reports whether the largest winning day stays inside the payout
// consistency share of the cycle's profit.
func consistent(days []float64, share float64) bool {
	if len(days) == 0 {
		return false
	}
	sum, max := 0.0, 0.0
	for _, d := range days {
		sum += d
		if d > max {
			max = d
		}
	}
	return max <= share*sum+1e-9
}

// nextDay advances past the next New York midnight, skipping weekends.
func nextDay(t time.Time) time.Time {
	t = t.Add(24 * time.Hour)
	for {
		switch risk.DayKey(t); t.Weekday() {
		case time.Saturday, time.Sunday:
			t = t.Add(24 * time.Hour)
			continue
		}
		return t
	}
}

func loadR(path string) ([]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		v, err := strconv.ParseFloat(line, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: %q: %w", path, line, err)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no R-multiples", path)
	}
	return out, sc.Err()
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}
