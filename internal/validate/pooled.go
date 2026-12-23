package validate

import (
	"fmt"
	"runtime"
	"sort"
	"sync"

	"perpquant/internal/backtest"
	"perpquant/internal/core"
	"perpquant/internal/walkforward"
)

type MarketData struct {
	MarketID     string
	Class        core.AssetClass
	OpenInterest float64
	Candles      []core.Candle
}

// PooledSweep evaluates every grid config as an equal-weight portfolio across
// markets: one parameter set must work everywhere, cutting the effective trial
// count and multiplying the sample behind each config.
func PooledSweep(markets []MarketData, cfg walkforward.Config) ([]SweepEntry, int, error) {
	if len(markets) == 0 {
		return nil, 0, fmt.Errorf("pooled: no markets")
	}
	grid := cfg.Grid
	if len(grid) == 0 {
		grid = walkforward.DefaultGrid()
	}
	workers := cfg.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	warm := 0
	for _, p := range grid {
		if lb := p.MaxLookback() * 2; lb > warm {
			warm = lb
		}
	}
	minLen := 1 << 62
	for _, m := range markets {
		if len(m.Candles) < minLen {
			minLen = len(m.Candles)
		}
	}
	if warm >= minLen {
		warm = minLen / 4
	}

	type job struct{ ci, mi int }
	perMarket := make([][]backtest.Result, len(grid))
	times := make([][]int64, len(markets))
	for mi, m := range markets {
		ts := make([]int64, 0, len(m.Candles)-warm)
		for _, c := range m.Candles[warm:] {
			ts = append(ts, c.CloseTime)
		}
		times[mi] = ts
	}
	for i := range perMarket {
		perMarket[i] = make([]backtest.Result, len(markets))
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for jb := range jobs {
				p, m := grid[jb.ci], markets[jb.mi]
				ens, err := p.Ensemble()
				if err == nil {
					var res backtest.Result
					res, err = backtest.Run(backtest.Config{
						Balance:          cfg.Balance,
						Risk:             cfg.Risk,
						RebalanceFrac:    p.RebalanceFrac,
						MinOrderNotional: cfg.MinOrderNotional,
						Series: []backtest.Series{{
							MarketID:     m.MarketID,
							Class:        m.Class,
							OpenInterest: m.OpenInterest,
							MaxNotional:  cfg.MaxNotional,
							Ensemble:     ens,
							Warmup:       m.Candles[:warm],
							Candles:      m.Candles[warm:],
						}},
						Interval: cfg.Interval,
					})
					if err == nil {
						if cfg.BetaAdjust || cfg.VolNormalize {
							closes := make([]float64, len(m.Candles))
							for k, cd := range m.Candles {
								closes[k] = cd.Close
							}
							mrets := MarketReturns(closes, warm)
							if cfg.BetaAdjust {
								res.BarReturns = BetaAdjust(res.BarReturns, mrets)
							}
							if cfg.VolNormalize {
								res.BarReturns = VolNormalizeBy(res.BarReturns, mrets)
							}
						}
						perMarket[jb.ci][jb.mi] = res
						continue
					}
				}
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}()
	}
	for ci := range grid {
		for mi := range markets {
			jobs <- job{ci, mi}
		}
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return nil, warm, firstErr
	}

	entries := make([]SweepEntry, len(grid))
	for ci, p := range grid {
		pooled := poolResults(perMarket[ci], times, cfg.Balance, cfg.Interval)
		entries[ci] = SweepEntry{Params: p, Result: pooled, Score: cfg.Objective.Score(pooled)}
	}
	return entries, warm, nil
}

// PoolReturns averages per-market bar returns aligned by timestamp; a market
// contributes only where it has data, so short histories do not truncate long ones.
func PoolReturns(times [][]int64, series [][]float64) []float64 {
	if len(series) == 0 {
		return nil
	}
	sums := map[int64]float64{}
	counts := map[int64]int{}
	for mi, rets := range series {
		ts := times[mi]
		n := len(rets)
		if len(ts) < n {
			n = len(ts)
		}
		for i := 0; i < n; i++ {
			sums[ts[i]] += rets[i]
			counts[ts[i]]++
		}
	}
	keys := make([]int64, 0, len(sums))
	for k := range sums {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := make([]float64, len(keys))
	for i, k := range keys {
		out[i] = sums[k] / float64(counts[k])
	}
	return out
}

func poolResults(results []backtest.Result, times [][]int64, balance float64, interval string) backtest.Result {
	series := make([][]float64, len(results))
	pooled := backtest.Result{}
	for i, r := range results {
		series[i] = r.BarReturns
		pooled.Fills += r.Fills
		pooled.Wins += r.Wins
		pooled.FeesPaid += r.FeesPaid
		pooled.SwapPaid += r.SwapPaid
		pooled.Turnover += r.Turnover / float64(len(results))
		if r.Stopped {
			pooled.Stopped = true
		}
	}
	pooled.BarReturns = PoolReturns(times, series)
	pooled.Bars = len(pooled.BarReturns)
	equity := balance
	peak := balance
	pooled.Equity = make([]float64, 0, len(pooled.BarReturns))
	for _, r := range pooled.BarReturns {
		equity *= 1 + r
		pooled.Equity = append(pooled.Equity, equity)
		if equity > peak {
			peak = equity
		}
		if dd := peak - equity; dd > pooled.MaxDrawdown {
			pooled.MaxDrawdown = dd
		}
	}
	pooled.FinalEquity = equity
	pooled.NetReturnPct = (equity/balance - 1) * 100
	pooled.MaxDDPct = pooled.MaxDrawdown / balance * 100
	pooled.SharpeAnnual = backtest.Sharpe(pooled.BarReturns, interval)
	return pooled
}
