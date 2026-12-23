package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/store"
	"perpquant/internal/walkforward"
)

func main() {
	dataDir := flag.String("data", "data", "journal root")
	provider := flag.String("provider", "binance", "provider")
	coin := flag.String("coin", "BTCUSDT", "venue symbol")
	interval := flag.String("interval", "1m", "candle interval")
	class := flag.String("class", "crypto", "asset class: crypto|forex|index")
	oi := flag.Float64("oi", 1e9, "assumed open interest USD")
	balance := flag.Float64("balance", 100000, "starting balance")
	dailyLoss := flag.Float64("daily-loss", 3, "daily loss pct")
	maxDD := flag.Float64("max-dd", 5, "max drawdown pct")
	buffer := flag.Float64("buffer", 25, "safety buffer pct")
	maxNotional := flag.Float64("max-notional", 20000, "max position notional")
	trainBars := flag.Int("train", 5000, "train bars per fold")
	testBars := flag.Int("test", 1000, "test bars per fold")
	embargoBars := flag.Int("embargo", 250, "embargo bars between train and test")
	ddPenalty := flag.Float64("dd-penalty", 0.5, "objective penalty per pct of max drawdown")
	turnoverPenalty := flag.Float64("turnover-penalty", 0.01, "objective penalty per 1x turnover")
	csvPath := flag.String("csv", "", "optional fold results CSV")
	gridKind := flag.String("grid", "trend", "signal grid: trend|legacy")
	flag.Parse()

	candles, err := store.ReadCandles(*dataDir, *provider, *coin, *interval)
	if err != nil {
		log.Fatal(err)
	}
	if len(candles) == 0 {
		log.Fatal("no candles in journal; run capture first")
	}

	cfg := walkforward.Config{
		MarketID:     *provider + "|" + *coin,
		Class:        core.AssetClass(*class),
		OpenInterest: *oi,
		Balance:      *balance,
		Risk: risk.Limits{
			StartingBalance:     *balance,
			DailyLossPct:        *dailyLoss,
			MaxDrawdownPct:      *maxDD,
			BufferPct:           *buffer,
			MaxPositionNotional: *maxNotional,
		},
		MaxNotional:      *maxNotional,
		MinOrderNotional: 100,
		Interval:         *interval,
		TrainBars:        *trainBars,
		TestBars:         *testBars,
		EmbargoBars:      *embargoBars,
		Objective:        walkforward.Objective{DDPenalty: *ddPenalty, TurnoverPenalty: *turnoverPenalty},
	}
	if *gridKind == "trend" {
		cfg.Grid = walkforward.TrendGridFor(*interval)
	}

	started := time.Now()
	report, err := walkforward.Run(candles, cfg)
	if err != nil {
		log.Fatal(err)
	}

	gridSize := len(cfg.Grid)
	if gridSize == 0 {
		gridSize = len(walkforward.DefaultGrid())
	}
	fmt.Printf("walk-forward  %s %s  %d candles  grid=%d  folds=%d  (%.1fs)\n",
		cfg.MarketID, *interval, len(candles), gridSize, len(report.Folds), time.Since(started).Seconds())
	fmt.Printf("windows       train=%d embargo=%d test=%d bars\n\n", *trainBars, *embargoBars, *testBars)
	for i, f := range report.Folds {
		from := time.UnixMilli(candles[f.Fold.TestStart].OpenTime).UTC().Format("01-02 15:04")
		to := time.UnixMilli(candles[f.Fold.TestEnd-1].CloseTime).UTC().Format("01-02 15:04")
		fmt.Printf("fold %d  test %s..%s  %s\n", i+1, from, to, f.Best)
		fmt.Printf("        train: ret %+6.2f%%  dd %5.2f%%  fills %4d | test(OOS): ret %+6.2f%%  dd %5.2f%%  fills %4d  sharpe %6.2f%s\n",
			f.Train.NetReturnPct, f.Train.MaxDDPct, f.Train.Fills,
			f.Test.NetReturnPct, f.Test.MaxDDPct, f.Test.Fills, f.Test.SharpeAnnual, stopped(f.Test.Stopped))
	}

	fmt.Printf("\nOOS compound return  %+7.2f%%\n", report.OOSReturnPct)
	fmt.Printf("OOS sharpe (ann.)    %7.2f\n", report.OOSSharpe)
	fmt.Printf("OOS worst fold DD    %7.2f%%\n", report.OOSMaxDDPct)
	fmt.Printf("OOS fills / fees     %d / %.2f\n", report.OOSFills, report.OOSFees)
	fmt.Printf("OOS risk stops       %d of %d folds\n", report.OOSStops, len(report.Folds))

	fmt.Println("\nparameter stability (picked per fold):")
	type kv struct {
		k string
		v int
	}
	var stability []kv
	for k, v := range report.ParamStability {
		stability = append(stability, kv{k, v})
	}
	sort.Slice(stability, func(i, k int) bool { return stability[i].v > stability[k].v })
	for _, s := range stability {
		fmt.Printf("  %dx  %s\n", s.v, s.k)
	}

	if *csvPath != "" {
		if err := writeCSV(*csvPath, candles, report); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("\nfold results written to %s\n", *csvPath)
	}
}

func stopped(s bool) string {
	if s {
		return "  RISK-STOPPED"
	}
	return ""
}

func writeCSV(path string, candles []core.Candle, report walkforward.Report) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	header := []string{"fold", "test_from", "test_to", "params", "train_ret_pct", "train_dd_pct",
		"test_ret_pct", "test_dd_pct", "test_sharpe", "test_fills", "test_fees", "test_turnover", "test_stopped"}
	if err := w.Write(header); err != nil {
		return err
	}
	for i, fr := range report.Folds {
		row := []string{
			fmt.Sprint(i + 1),
			time.UnixMilli(candles[fr.Fold.TestStart].OpenTime).UTC().Format(time.RFC3339),
			time.UnixMilli(candles[fr.Fold.TestEnd-1].CloseTime).UTC().Format(time.RFC3339),
			fr.Best.String(),
			fmt.Sprintf("%.4f", fr.Train.NetReturnPct),
			fmt.Sprintf("%.4f", fr.Train.MaxDDPct),
			fmt.Sprintf("%.4f", fr.Test.NetReturnPct),
			fmt.Sprintf("%.4f", fr.Test.MaxDDPct),
			fmt.Sprintf("%.4f", fr.Test.SharpeAnnual),
			fmt.Sprint(fr.Test.Fills),
			fmt.Sprintf("%.2f", fr.Test.FeesPaid),
			fmt.Sprintf("%.4f", fr.Test.Turnover),
			fmt.Sprint(fr.Test.Stopped),
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}
