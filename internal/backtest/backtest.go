package backtest

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"

	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
	"perpquant/internal/vol"
)

type Series struct {
	MarketID     string
	Class        core.AssetClass
	OpenInterest float64
	MaxNotional  float64
	Ensemble     *signal.Ensemble
	Warmup       []core.Candle
	Candles      []core.Candle
}

type Config struct {
	Balance          float64
	Risk             risk.Limits
	RebalanceFrac    float64
	MinOrderNotional float64
	MaxGrossNotional float64
	Series           []Series
	Interval         string
	Sizing           *sizing.Config
	EWMALambda       float64
	EmulateStops     bool
	ProfitTrigger    float64
	ProfitTrail      float64
}

type Result struct {
	Bars         int
	FinalEquity  float64
	NetReturnPct float64
	MaxDrawdown  float64
	MaxDDPct     float64
	SharpeAnnual float64
	Fills        int
	Wins         int
	FeesPaid     float64
	SwapPaid     float64
	Turnover     float64
	Stopped      bool
	Equity       []float64
	BarReturns   []float64
	FillLog      []TimedFill
}

type TimedFill struct {
	CloseTime int64
	execsim.Fill
}

func Run(cfg Config) (Result, error) {
	if len(cfg.Series) == 0 {
		return Result{}, fmt.Errorf("backtest: no series")
	}
	specs := map[string]execsim.MarketSpec{}
	var markets []engine.MarketConfig
	total := 0
	for _, s := range cfg.Series {
		if len(s.Candles) == 0 {
			return Result{}, fmt.Errorf("backtest: series %s has no candles", s.MarketID)
		}
		specs[s.MarketID] = execsim.MarketSpec{Class: s.Class, OpenInterestUsd: s.OpenInterest}
		markets = append(markets, engine.MarketConfig{ID: s.MarketID, MaxNotional: s.MaxNotional, Ensemble: s.Ensemble})
		for _, c := range s.Warmup {
			s.Ensemble.Update(c)
		}
		total += len(s.Candles)
	}
	merged := make([]core.Candle, 0, total)
	for _, s := range cfg.Series {
		merged = append(merged, s.Candles...)
	}
	sort.SliceStable(merged, func(i, k int) bool { return merged[i].CloseTime < merged[k].CloseTime })

	acct := execsim.NewAccount(cfg.Balance, specs)
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(cfg.Risk)
	eng := engine.New(engine.Config{
		RebalanceFrac:     cfg.RebalanceFrac,
		MinOrderNotional:  cfg.MinOrderNotional,
		MaxGrossNotional:  cfg.MaxGrossNotional,
		EmulateStops:      cfg.EmulateStops,
		ProfitTriggerFrac: cfg.ProfitTrigger,
		ProfitTrailFrac:   cfg.ProfitTrail,
	}, markets, env, exec)
	eng.Log = log.New(io.Discard, "", 0)

	var ctrl *sizing.Controller
	ewmas := map[string]*vol.EWMA{}
	if cfg.Sizing != nil {
		ctrl = sizing.NewController(*cfg.Sizing, env)
		eng.Sizer = ctrl
		lambda := cfg.EWMALambda
		if lambda == 0 {
			lambda = 0.97
		}
		barsPerDay := 86400 / IntervalSeconds(cfg.Interval)
		for _, s := range cfg.Series {
			ewmas[s.MarketID] = vol.NewEWMA(lambda, barsPerDay)
		}
	}

	ctx := context.Background()
	res := Result{Bars: len(merged)}
	res.Equity = make([]float64, 0, len(merged))
	marks := map[string]float64{}
	prevCloses := map[string]float64{}
	peak := cfg.Balance
	prevEq := cfg.Balance
	var lastHour int64 = -1
	for _, c := range merged {
		key := c.Provider + "|" + c.Symbol
		if ctrl != nil && c.Final {
			if pc := prevCloses[key]; pc > 0 && c.Close > 0 {
				ew := ewmas[key]
				ew.Update(c.Close/pc - 1)
				if ew.Ready() {
					ctrl.SetVol(key, ew.Daily())
				}
			}
			prevCloses[key] = c.Close
		}
		marks[key] = c.Close
		hour := c.CloseTime / 3_600_000
		if lastHour >= 0 && hour > lastHour {
			for h := lastHour; h < hour; h++ {
				acct.ApplySwapHour(marks)
			}
		}
		lastHour = hour
		before := len(acct.Fills)
		if err := eng.OnCandle(ctx, c); err != nil {
			return res, err
		}
		for _, f := range acct.Fills[before:] {
			res.FillLog = append(res.FillLog, TimedFill{CloseTime: c.CloseTime, Fill: f})
		}
		eq := acct.Equity(marks)
		res.Equity = append(res.Equity, eq)
		if prevEq > 0 {
			res.BarReturns = append(res.BarReturns, eq/prevEq-1)
		}
		prevEq = eq
		if eq > peak {
			peak = eq
		}
		if dd := peak - eq; dd > res.MaxDrawdown {
			res.MaxDrawdown = dd
		}
	}
	res.FinalEquity = acct.Equity(marks)
	res.NetReturnPct = (res.FinalEquity/cfg.Balance - 1) * 100
	res.MaxDDPct = res.MaxDrawdown / cfg.Balance * 100
	res.Fills = len(acct.Fills)
	for _, f := range acct.Fills {
		if f.Realized > 0 {
			res.Wins++
		}
		res.Turnover += f.Notional
	}
	res.Turnover /= cfg.Balance
	res.FeesPaid = acct.FeesPaid
	res.SwapPaid = acct.SwapPaid
	res.Stopped = eng.Stopped()
	res.SharpeAnnual = sharpe(res.BarReturns, cfg.Interval)
	return res, nil
}

// Sharpe annualizes the mean/sd of bar returns for the given interval.
func Sharpe(returns []float64, interval string) float64 {
	return sharpe(returns, interval)
}

func sharpe(returns []float64, interval string) float64 {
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
	return mean / sd * math.Sqrt(BarsPerYear(interval))
}

// BarsPerYear assumes 24/7 markets, matching crypto and the platform's FX perps.
func BarsPerYear(interval string) float64 {
	sec := IntervalSeconds(interval)
	if sec <= 0 {
		return 0
	}
	return 365 * 24 * 3600 / sec
}

func IntervalSeconds(interval string) float64 {
	if interval == "" {
		return 0
	}
	unit := interval[len(interval)-1]
	n, err := strconv.Atoi(strings.TrimSuffix(interval, string(unit)))
	if err != nil || n <= 0 {
		return 0
	}
	switch unit {
	case 's':
		return float64(n)
	case 'm':
		return float64(n) * 60
	case 'h':
		return float64(n) * 3600
	case 'd':
		return float64(n) * 86400
	case 'w':
		return float64(n) * 7 * 86400
	default:
		return 0
	}
}
