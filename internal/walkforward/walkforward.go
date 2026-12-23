package walkforward

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"

	"perpquant/internal/backtest"
	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
)

type Params struct {
	Spec          signal.Spec
	RebalanceFrac float64
}

func (p Params) String() string {
	return fmt.Sprintf("%s rebal=%.2f", p.Spec.String(), p.RebalanceFrac)
}

func (p Params) Ensemble() (*signal.Ensemble, error) {
	return p.Spec.Build()
}

// MaxLookback sizes the warmup window a parameter set needs before trading.
func (p Params) MaxLookback() int {
	return p.Spec.MaxLookback()
}

func LegacyParams(momFast, momSlow, mrN int, momWeight, rebalanceFrac float64) Params {
	return Params{
		Spec: signal.Spec{
			{Kind: "emax", A: momFast, B: momSlow, Weight: momWeight},
			{Kind: "meanrev", A: mrN, Weight: 1 - momWeight},
		},
		RebalanceFrac: rebalanceFrac,
	}
}

// DefaultGrid is the legacy EMA-cross/mean-reversion sweep.
func DefaultGrid() []Params {
	var grid []Params
	for _, fast := range []int{10, 20, 40} {
		for _, slow := range []int{60, 120, 240} {
			if slow <= fast*2 {
				continue
			}
			for _, mrn := range []int{20, 40, 80} {
				for _, w := range []float64{0, 0.5, 1} {
					for _, rf := range []float64{0.10, 0.25} {
						grid = append(grid, LegacyParams(fast, slow, mrn, w, rf))
					}
				}
			}
		}
	}
	return dedupe(grid)
}

// TrendGrid sweeps the literature-backed daily-horizon sleeve: normalized
// time-series momentum, long-only Donchian breakout, and their blends.
// Lookbacks are in bars; pick a grid matched to the candle interval.
func TrendGrid(tsmN []int, donchian [][2]int) []Params {
	var grid []Params
	for _, rf := range []float64{0.10, 0.25} {
		for _, n := range tsmN {
			grid = append(grid, Params{Spec: signal.Spec{{Kind: "tsm", A: n, Weight: 1}}, RebalanceFrac: rf})
		}
		for _, d := range donchian {
			grid = append(grid, Params{Spec: signal.Spec{{Kind: "donchian", A: d[0], B: d[1], Weight: 1}}, RebalanceFrac: rf})
		}
		for _, n := range tsmN {
			for _, d := range donchian {
				grid = append(grid, Params{Spec: signal.Spec{
					{Kind: "tsm", A: n, Weight: 0.5},
					{Kind: "donchian", A: d[0], B: d[1], Weight: 0.5},
				}, RebalanceFrac: rf})
			}
		}
	}
	return dedupe(grid)
}

// FXGrid targets the intraday mean-reversion sleeve on hourly FX bars.
func FXGrid() []Params {
	var grid []Params
	for _, rf := range []float64{0.10, 0.25} {
		for _, n := range []int{12, 24, 48, 96, 168} {
			grid = append(grid, Params{Spec: signal.Spec{{Kind: "meanrev", A: n, Weight: 1}}, RebalanceFrac: rf})
		}
		for _, n := range []int{24, 168} {
			grid = append(grid, Params{Spec: signal.Spec{{Kind: "tsm", A: n, Weight: 1}}, RebalanceFrac: rf})
		}
		for _, mr := range []int{24, 96} {
			grid = append(grid, Params{Spec: signal.Spec{
				{Kind: "meanrev", A: mr, Weight: 0.5},
				{Kind: "tsm", A: 168, Weight: 0.5},
			}, RebalanceFrac: rf})
		}
	}
	return dedupe(grid)
}

// TSMFilterGrid sweeps conviction deadbands on hourly TSM (the cost-aware
// trade filter), for the regime study on single markets.
func TSMFilterGrid() []Params {
	var grid []Params
	for _, rf := range []float64{0.10, 0.25} {
		for _, n := range []int{168, 336, 504} {
			for _, th := range []int{0, 25, 50} {
				grid = append(grid, Params{Spec: signal.Spec{{Kind: "tsmf", A: n, B: th, Weight: 1}}, RebalanceFrac: rf})
			}
		}
	}
	return dedupe(grid)
}

// TrendGridFor returns interval-appropriate lookbacks for the trend sleeve.
func TrendGridFor(interval string) []Params {
	switch interval {
	case "1d":
		// includes the canonical 3-12 month CTA lookbacks
		return TrendGrid([]int{14, 28, 56, 126, 252}, [][2]int{{20, 10}, {55, 20}, {100, 50}, {200, 100}})
	case "4h":
		return TrendGrid([]int{42, 84, 168}, [][2]int{{60, 30}, {120, 60}})
	default:
		return TrendGrid([]int{24, 72, 168, 336}, [][2]int{{120, 60}, {240, 120}, {480, 240}})
	}
}

func dedupe(grid []Params) []Params {
	seen := map[string]bool{}
	out := grid[:0]
	for _, p := range grid {
		k := p.String()
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	return out
}

type Fold struct {
	TrainStart, TrainEnd int
	TestStart, TestEnd   int
}

// MakeFolds builds sliding train/test windows with an embargo gap between them.
func MakeFolds(n, trainBars, testBars, embargoBars int) []Fold {
	var folds []Fold
	for start := 0; ; start += testBars {
		trainEnd := start + trainBars
		testStart := trainEnd + embargoBars
		testEnd := testStart + testBars
		if testEnd > n {
			break
		}
		folds = append(folds, Fold{TrainStart: start, TrainEnd: trainEnd, TestStart: testStart, TestEnd: testEnd})
	}
	return folds
}

type Objective struct {
	DDPenalty       float64
	TurnoverPenalty float64
}

func (o Objective) Score(r backtest.Result) float64 {
	return r.NetReturnPct - o.DDPenalty*r.MaxDDPct - o.TurnoverPenalty*r.Turnover
}

type Config struct {
	MarketID         string
	Class            core.AssetClass
	OpenInterest     float64
	Balance          float64
	Risk             risk.Limits
	MaxNotional      float64
	MinOrderNotional float64
	Interval         string
	TrainBars        int
	TestBars         int
	EmbargoBars      int
	Grid             []Params
	Objective        Objective
	Workers          int
	BetaAdjust       bool
	VolNormalize     bool
}

type FoldResult struct {
	Fold       Fold
	Best       Params
	TrainScore float64
	Train      backtest.Result
	Test       backtest.Result
}

type Report struct {
	Folds          []FoldResult
	OOSReturnPct   float64
	OOSSharpe      float64
	OOSMaxDDPct    float64
	OOSFills       int
	OOSFees        float64
	OOSStops       int
	ParamStability map[string]int
}

func Run(candles []core.Candle, cfg Config) (Report, error) {
	if cfg.Workers <= 0 {
		cfg.Workers = runtime.NumCPU()
	}
	if len(cfg.Grid) == 0 {
		cfg.Grid = DefaultGrid()
	}
	folds := MakeFolds(len(candles), cfg.TrainBars, cfg.TestBars, cfg.EmbargoBars)
	if len(folds) == 0 {
		return Report{}, fmt.Errorf("walkforward: %d candles too few for train=%d embargo=%d test=%d",
			len(candles), cfg.TrainBars, cfg.EmbargoBars, cfg.TestBars)
	}
	report := Report{ParamStability: map[string]int{}}
	var oosReturns []float64
	compound := 1.0

	for _, fold := range folds {
		best, trainScore, trainRes, err := sweep(candles, fold, cfg)
		if err != nil {
			return report, err
		}
		testRes, err := runSlice(candles, best, fold.TestStart, fold.TestEnd, cfg)
		if err != nil {
			return report, err
		}
		report.Folds = append(report.Folds, FoldResult{
			Fold: fold, Best: best, TrainScore: trainScore, Train: trainRes, Test: testRes,
		})
		report.ParamStability[best.String()]++
		compound *= 1 + testRes.NetReturnPct/100
		oosReturns = append(oosReturns, testRes.BarReturns...)
		if testRes.MaxDDPct > report.OOSMaxDDPct {
			report.OOSMaxDDPct = testRes.MaxDDPct
		}
		report.OOSFills += testRes.Fills
		report.OOSFees += testRes.FeesPaid
		if testRes.Stopped {
			report.OOSStops++
		}
	}
	report.OOSReturnPct = (compound - 1) * 100
	report.OOSSharpe = sharpeOf(oosReturns, cfg.Interval)
	return report, nil
}

func sweep(candles []core.Candle, fold Fold, cfg Config) (Params, float64, backtest.Result, error) {
	type outcome struct {
		params Params
		score  float64
		res    backtest.Result
		err    error
	}
	jobs := make(chan Params)
	results := make(chan outcome)
	var wg sync.WaitGroup
	for w := 0; w < cfg.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				res, err := runSlice(candles, p, fold.TrainStart, fold.TrainEnd, cfg)
				results <- outcome{params: p, score: cfg.Objective.Score(res), res: res, err: err}
			}
		}()
	}
	go func() {
		for _, p := range cfg.Grid {
			jobs <- p
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	var all []outcome
	for o := range results {
		if o.err != nil {
			return Params{}, 0, backtest.Result{}, o.err
		}
		all = append(all, o)
	}
	sort.Slice(all, func(i, k int) bool {
		if all[i].score != all[k].score {
			return all[i].score > all[k].score
		}
		if all[i].res.Turnover != all[k].res.Turnover {
			return all[i].res.Turnover < all[k].res.Turnover
		}
		return all[i].params.String() < all[k].params.String()
	})
	top := all[0]
	return top.params, top.score, top.res, nil
}

func runSlice(candles []core.Candle, p Params, start, end int, cfg Config) (backtest.Result, error) {
	warmBars := p.MaxLookback() * 2
	warmStart := start - warmBars
	if warmStart < 0 {
		warmStart = 0
	}
	ens, err := p.Ensemble()
	if err != nil {
		return backtest.Result{}, err
	}
	return backtest.Run(backtest.Config{
		Balance:          cfg.Balance,
		Risk:             cfg.Risk,
		RebalanceFrac:    p.RebalanceFrac,
		MinOrderNotional: cfg.MinOrderNotional,
		Series: []backtest.Series{{
			MarketID:     cfg.MarketID,
			Class:        cfg.Class,
			OpenInterest: cfg.OpenInterest,
			MaxNotional:  cfg.MaxNotional,
			Ensemble:     ens,
			Warmup:       candles[warmStart:start],
			Candles:      candles[start:end],
		}},
		Interval: cfg.Interval,
	})
}

func sharpeOf(returns []float64, interval string) float64 {
	if len(returns) < 2 {
		return 0
	}
	mean := 0.0
	for _, r := range returns {
		mean += r
	}
	mean /= float64(len(returns))
	variance := 0.0
	for _, r := range returns {
		variance += (r - mean) * (r - mean)
	}
	sd := math.Sqrt(variance / float64(len(returns)-1))
	if sd == 0 {
		return 0
	}
	return mean / sd * math.Sqrt(backtest.BarsPerYear(interval))
}
