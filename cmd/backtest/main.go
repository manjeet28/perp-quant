package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"perpquant/internal/backtest"
	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
	"perpquant/internal/store"
)

func main() {
	dataDir := flag.String("data", "data", "journal root")
	provider := flag.String("provider", "binance", "provider")
	coin := flag.String("coin", "BTCUSDT", "venue symbol")
	interval := flag.String("interval", "1m", "candle interval")
	class := flag.String("class", "crypto", "asset class: crypto|forex|index")
	oi := flag.Float64("oi", 1e9, "assumed open interest USD for slippage tier")
	balance := flag.Float64("balance", 100000, "starting balance")
	dailyLoss := flag.Float64("daily-loss", 3, "daily loss pct")
	maxDD := flag.Float64("max-dd", 5, "max drawdown pct")
	buffer := flag.Float64("buffer", 25, "safety buffer pct of each allowance")
	maxNotional := flag.Float64("max-notional", 20000, "max position notional")
	momFast := flag.Int("mom-fast", 20, "momentum fast EMA")
	momSlow := flag.Int("mom-slow", 60, "momentum slow EMA")
	mrN := flag.Int("mr-n", 40, "mean reversion window")
	momWeight := flag.Float64("mom-weight", 0.5, "momentum weight (meanrev gets the rest)")
	rebalance := flag.Float64("rebalance", 0.10, "rebalance fraction of max notional")
	tsmThreshold := flag.Int("tsm-threshold", 0, "use pure filtered TSM with this deadband (hundredths)")
	tsmBinary := flag.Bool("tsm-binary", false, "bang-bang TSM")
	tsmN := flag.Int("tsm-n", 168, "TSM lookback when tsm-threshold > 0")
	dailyVolTarget := flag.Float64("daily-vol-target", 0, "vol-target sizing (fraction of starting balance)")
	cushionMult := flag.Float64("cushion-mult", 4, "cushion multiplier for dynamic sizing")
	emulateStops := flag.Bool("emulate-stops", false, "replay intra-bar budget stops and profit ratchet")
	profitTrigger := flag.Float64("profit-trigger", 0, "ratchet trigger (fraction of starting balance)")
	profitTrail := flag.Float64("profit-trail", 0.015, "ratchet trail (fraction of starting balance)")
	from := flag.String("from", "", "score only bars at or after this RFC3339 time; earlier bars warm the signals")
	to := flag.String("to", "", "score only bars before this RFC3339 time")
	trace := flag.Bool("trace", false, "print every simulated fill")
	flag.Parse()

	candles, err := store.ReadCandles(*dataDir, *provider, *coin, *interval)
	if err != nil {
		log.Fatal(err)
	}
	if len(candles) == 0 {
		log.Fatal("no candles in journal; run capture first")
	}
	warm, candles := window(candles, *from, *to)

	var members []signal.Weighted
	if *momWeight > 0 {
		members = append(members, signal.Weighted{Signal: signal.NewMomentum(*momFast, *momSlow), Weight: *momWeight})
	}
	if *momWeight < 1 {
		members = append(members, signal.Weighted{Signal: signal.NewMeanRev(*mrN), Weight: 1 - *momWeight})
	}
	if *tsmThreshold > 0 {
		kind := "tsmf"
		if *tsmBinary {
			kind = "tsmb"
		}
		spec := signal.Spec{{Kind: kind, A: *tsmN, B: *tsmThreshold, Weight: 1}}
		ens, err := spec.Build()
		if err != nil {
			log.Fatal(err)
		}
		members = ens.Members
	}

	marketID := *provider + "|" + *coin
	var sz *sizing.Config
	if *dailyVolTarget > 0 {
		sz = &sizing.Config{CushionMult: *cushionMult, VolBudgetFrac: 0.33, MaxNotional: *maxNotional, DailyVolTarget: *dailyVolTarget}
	}
	res, err := backtest.Run(backtest.Config{
		Sizing:  sz,
		Balance: *balance,
		Risk: risk.Limits{
			StartingBalance:     *balance,
			DailyLossPct:        *dailyLoss,
			MaxDrawdownPct:      *maxDD,
			BufferPct:           *buffer,
			MaxPositionNotional: *maxNotional,
		},
		RebalanceFrac:    *rebalance,
		MinOrderNotional: 100,
		EmulateStops:     *emulateStops,
		ProfitTrigger:    *profitTrigger,
		ProfitTrail:      *profitTrail,
		Series: []backtest.Series{{
			MarketID:     marketID,
			Class:        core.AssetClass(*class),
			OpenInterest: *oi,
			MaxNotional:  *maxNotional,
			Ensemble:     &signal.Ensemble{Members: members},
			Warmup:       warm,
			Candles:      candles,
		}},
		Interval: *interval,
	})
	if err != nil {
		log.Fatal(err)
	}

	t0 := time.UnixMilli(candles[0].OpenTime).UTC().Format("2006-01-02 15:04")
	t1 := time.UnixMilli(candles[len(candles)-1].CloseTime).UTC().Format("2006-01-02 15:04")
	fmt.Printf("market        %s %s (%d candles, %s -> %s UTC, %d warmup)\n", marketID, *interval, res.Bars, t0, t1, len(warm))
	fmt.Printf("final equity  %.2f (%+.2f%%)   sharpe(ann) %.2f\n", res.FinalEquity, res.NetReturnPct, res.SharpeAnnual)
	fmt.Printf("max drawdown  %.2f (%.2f%% of start)\n", res.MaxDrawdown, res.MaxDDPct)
	fmt.Printf("fills         %d (%d realized wins)   turnover %.1fx\n", res.Fills, res.Wins, res.Turnover)
	fmt.Printf("fees paid     %.2f   swap paid %.2f\n", res.FeesPaid, res.SwapPaid)
	fmt.Printf("risk stopped  %v\n", res.Stopped)
	if *trace {
		fmt.Println("\nsimulated fills:")
		for _, f := range res.FillLog {
			fmt.Printf("  %s %-16s %-4s %12.4f @ %11.4f notional %10.0f fee %8.2f realized %+9.2f\n",
				time.UnixMilli(f.CloseTime).UTC().Format("01-02 15:04"), f.Market, f.Side, f.Size, f.Price, f.Notional, f.Fee, f.Realized)
		}
	}
}

func window(candles []core.Candle, from, to string) (warm, body []core.Candle) {
	body = candles
	if to != "" {
		t, err := time.Parse(time.RFC3339, to)
		if err != nil {
			log.Fatalf("-to: %v", err)
		}
		cut := t.UnixMilli()
		var kept []core.Candle
		for _, c := range body {
			if c.OpenTime < cut {
				kept = append(kept, c)
			}
		}
		body = kept
	}
	if from == "" {
		return nil, body
	}
	t, err := time.Parse(time.RFC3339, from)
	if err != nil {
		log.Fatalf("-from: %v", err)
	}
	cut := t.UnixMilli()
	for i, c := range body {
		if c.OpenTime >= cut {
			return body[:i], body[i:]
		}
	}
	log.Fatalf("-from %s is after the last candle", from)
	return nil, nil
}
