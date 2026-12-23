package validate

import (
	"runtime"
	"sync"

	"perpquant/internal/backtest"
	"perpquant/internal/core"
	"perpquant/internal/walkforward"
)

type SweepEntry struct {
	Params walkforward.Params
	Result backtest.Result
	Score  float64
}

// FullSampleSweep runs every grid config over the full sample with one shared
// warmup so every config's bar-return series is aligned for the block matrix.
func FullSampleSweep(candles []core.Candle, cfg walkforward.Config) ([]SweepEntry, int, error) {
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
	if warm >= len(candles) {
		warm = len(candles) / 4
	}

	entries := make([]SweepEntry, len(grid))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				p := grid[i]
				ens, err := p.Ensemble()
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					continue
				}
				res, err := backtest.Run(backtest.Config{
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
						Warmup:       candles[:warm],
						Candles:      candles[warm:],
					}},
					Interval: cfg.Interval,
				})
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					continue
				}
				entries[i] = SweepEntry{Params: p, Result: res, Score: cfg.Objective.Score(res)}
			}
		}()
	}
	for i := range grid {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return nil, warm, firstErr
	}
	return entries, warm, nil
}

// BestEntry picks the highest score with deterministic tie-breaking.
func BestEntry(entries []SweepEntry) SweepEntry {
	best := entries[0]
	for _, e := range entries[1:] {
		if e.Score > best.Score ||
			(e.Score == best.Score && e.Result.Turnover < best.Result.Turnover) ||
			(e.Score == best.Score && e.Result.Turnover == best.Result.Turnover && e.Params.String() < best.Params.String()) {
			best = e
		}
	}
	return best
}
