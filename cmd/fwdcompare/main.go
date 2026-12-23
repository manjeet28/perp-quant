package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"time"

	"perpquant/internal/backtest"
	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/store"
)

func main() {
	dataDir := flag.String("data", "data", "journal root")
	coin := flag.String("coin", "BTCUSDT", "venue symbol")
	interval := flag.String("interval", "1h", "candle interval")
	tsm := flag.Int("tsm", 168, "TSM lookback")
	thr := flag.Int("threshold", 25, "conviction deadband, hundredths")
	kind := flag.String("kind", "tsmf", "signal kind")
	balance := flag.Float64("balance", 100000, "starting balance")
	maxNotional := flag.Float64("max-notional", 290000, "max position notional")
	rebal := flag.Float64("rebalance", 0.10, "rebalance fraction")
	oi := flag.Float64("oi", 8.2e9, "open interest usd")
	flag.Parse()

	candles, err := store.ReadCandles(*dataDir, "binance", *coin, *interval)
	if err != nil && len(candles) == 0 {
		log.Fatal(err)
	}
	if len(candles) < *tsm+10 {
		log.Fatalf("only %d candles", len(candles))
	}
	spec := signal.Spec{{Kind: *kind, A: *tsm, B: *thr, Weight: 1}}
	ens, err := spec.Build()
	if err != nil {
		log.Fatal(err)
	}
	warm := candles[:*tsm]
	body := candles[*tsm:]

	cfg := backtest.Config{
		Balance:          *balance,
		Risk:             risk.Limits{StartingBalance: *balance, DailyLossPct: 4, MaxDrawdownPct: 6, BufferPct: 25, MaxPositionNotional: *maxNotional},
		RebalanceFrac:    *rebal,
		MinOrderNotional: 100,
		Interval:         *interval,
		Series: []backtest.Series{{
			MarketID: "binance|" + *coin, Class: core.Crypto, OpenInterest: *oi,
			MaxNotional: *maxNotional, Ensemble: ens, Warmup: warm, Candles: body,
		}},
	}
	res, err := backtest.Run(cfg)
	if err != nil {
		log.Fatal(err)
	}

	t0 := time.UnixMilli(body[0].OpenTime).UTC()
	t1 := time.UnixMilli(body[len(body)-1].OpenTime).UTC()
	days := t1.Sub(t0).Hours() / 24
	years := days / 365.25

	fmt.Printf("%s %s  %s  %s -> %s  (%.0f days / %.2f y, %d bars)\n",
		*coin, *interval, spec.String(), t0.Format("2006-01-02"), t1.Format("2006-01-02"), days, years, res.Bars)
	fmt.Printf("net return %+.2f%%  final equity %.0f  maxDD %.2f%%  Sharpe(ann) %.3f  stopped=%v\n",
		res.NetReturnPct, res.FinalEquity, res.MaxDDPct, res.SharpeAnnual, res.Stopped)
	fmt.Printf("fills %d (%.2f/day, %.1f/month)  wins %d  fees %.0f  swap %.0f  turnover %.1fx\n",
		res.Fills, float64(res.Fills)/days, float64(res.Fills)/days*30.44, res.Wins, res.FeesPaid, res.SwapPaid, res.Turnover)

	// per-bar return stats -> what a short forward window can even show
	mean, sd := meanSD(res.BarReturns)
	barsPerYear := backtest.BarsPerYear(*interval)
	fmt.Printf("per-bar return mean %+.6f%%  sd %.4f%%  (daily sd %.3f%%)\n",
		mean*100, sd*100, sd*math.Sqrt(24)*100)

	fmt.Println("\ndetection power for the forward test (t = SR*sqrt(years)):")
	sr := res.SharpeAnnual
	for _, t := range []float64{1, 1.65, 2} {
		if sr > 0 {
			y := (t / sr) * (t / sr)
			fmt.Printf("  t=%.2f  needs %.2f years (%.0f days, ~%.0f fills) of forward data\n",
				t, y, y*365.25, y*365.25*float64(res.Fills)/days)
		}
	}
	_ = barsPerYear
}

func meanSD(xs []float64) (float64, float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	m := s / float64(len(xs))
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	if len(xs) < 2 {
		return m, 0
	}
	return m, math.Sqrt(ss / float64(len(xs)-1))
}
