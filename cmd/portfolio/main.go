package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"perpquant/internal/backtest"
	"perpquant/internal/config"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
	"perpquant/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	interval := flag.String("interval", "1h", "candle interval")
	balance := flag.Float64("balance", 100000, "starting balance")
	dailyLoss := flag.Float64("daily-loss", 3, "daily loss pct")
	maxDD := flag.Float64("max-dd", 6, "max drawdown pct")
	buffer := flag.Float64("buffer", 25, "safety buffer pct")
	tsmN := flag.Int("tsm", 168, "TSM lookback bars")
	donEntry := flag.Int("don-entry", 240, "Donchian entry bars")
	donExit := flag.Int("don-exit", 120, "Donchian exit bars")
	volBudget := flag.Float64("vol-budget", 0.33, "fraction of cushion for one daily sigma")
	cushionMult := flag.Float64("cushion-mult", 4, "max exposure per $ of cushion")
	perMarketCap := flag.Float64("market-cap", 30000, "per-market notional cap")
	grossCap := flag.Float64("gross-cap", 60000, "portfolio gross notional cap")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if len(cfg.Markets) == 0 {
		log.Fatal("no markets configured")
	}

	spec := signal.Spec{
		{Kind: "tsm", A: *tsmN, Weight: 0.5},
		{Kind: "donchian", A: *donEntry, B: *donExit, Weight: 0.5},
	}
	var series []backtest.Series
	var names []string
	minBars := 1 << 62
	for _, m := range cfg.Markets {
		candles, err := store.ReadCandles(cfg.DataDir, m.Provider, m.Coin, *interval)
		if err != nil || len(candles) == 0 {
			log.Printf("skipping %s: no %s candles", m.ID, *interval)
			continue
		}
		ens, err := spec.Build()
		if err != nil {
			log.Fatal(err)
		}
		warm := spec.MaxLookback() * 2
		if warm >= len(candles) {
			warm = len(candles) / 4
		}
		series = append(series, backtest.Series{
			MarketID:     m.ID,
			Class:        m.Class,
			OpenInterest: 1e9,
			MaxNotional:  *perMarketCap,
			Ensemble:     ens,
			Warmup:       candles[:warm],
			Candles:      candles[warm:],
		})
		names = append(names, m.Coin)
		if len(candles)-warm < minBars {
			minBars = len(candles) - warm
		}
	}
	if len(series) == 0 {
		log.Fatal("no series loaded")
	}

	res, err := backtest.Run(backtest.Config{
		Balance: *balance,
		Risk: risk.Limits{
			StartingBalance:     *balance,
			DailyLossPct:        *dailyLoss,
			MaxDrawdownPct:      *maxDD,
			BufferPct:           *buffer,
			MaxPositionNotional: *perMarketCap,
		},
		RebalanceFrac:    0.15,
		MinOrderNotional: 100,
		MaxGrossNotional: *grossCap,
		Series:           series,
		Interval:         *interval,
		Sizing: &sizing.Config{
			CushionMult:   *cushionMult,
			VolBudgetFrac: *volBudget,
			MaxNotional:   *perMarketCap,
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	days := float64(minBars) * backtest.IntervalSeconds(*interval) / 86400
	fmt.Printf("portfolio     %s  %s  (%s, ~%.0f days)\n", strings.Join(names, "+"), spec.String(), *interval, days)
	fmt.Printf("final equity  %.2f (%+.2f%%)   sharpe(ann) %.2f\n", res.FinalEquity, res.NetReturnPct, res.SharpeAnnual)
	fmt.Printf("max drawdown  %.2f (%.2f%% of start)\n", res.MaxDrawdown, res.MaxDDPct)
	fmt.Printf("fills         %d (%d wins)   turnover %.1fx   fees %.2f   swap %.2f\n",
		res.Fills, res.Wins, res.Turnover, res.FeesPaid, res.SwapPaid)
	fmt.Printf("risk stopped  %v\n", res.Stopped)
}
