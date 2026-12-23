package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/store"
	"perpquant/internal/validate"
	"perpquant/internal/walkforward"
)

func main() {
	dataDir := flag.String("data", "data", "journal root")
	provider := flag.String("provider", "binance", "provider")
	coin := flag.String("coin", "BTCUSDT", "venue symbol (single-market mode)")
	coins := flag.String("coins", "", "comma-separated symbols for pooled selection")
	universePath := flag.String("universe", "", "pool over a universe.json")
	top := flag.Int("top", 0, "with -universe: top N entries")
	interval := flag.String("interval", "1h", "candle interval")
	class := flag.String("class", "crypto", "asset class")
	oi := flag.Float64("oi", 1e9, "assumed open interest USD (when not from universe)")
	balance := flag.Float64("balance", 100000, "starting balance")
	dailyLoss := flag.Float64("daily-loss", 3, "daily loss pct")
	maxDD := flag.Float64("max-dd", 5, "max drawdown pct")
	buffer := flag.Float64("buffer", 25, "safety buffer pct")
	maxNotional := flag.Float64("max-notional", 20000, "max position notional")
	blocks := flag.Int("blocks", 12, "CSCV blocks (even)")
	nullRuns := flag.Int("null-runs", 3, "null-data falsification runs")
	seed := flag.Int64("seed", 42, "null shuffle seed")
	ddPenalty := flag.Float64("dd-penalty", 0.5, "objective DD penalty")
	turnoverPenalty := flag.Float64("turnover-penalty", 0.01, "objective turnover penalty")
	gridKind := flag.String("grid", "trend", "signal grid: trend|legacy|fx|tsmf")
	betaAdjust := flag.Bool("beta-adjust", true, "score alpha over per-market OLS beta instead of raw returns")
	volNormalize := flag.Bool("vol-normalize", true, "scale each market's returns by trailing inverse market vol before pooling")
	flag.Parse()

	markets, err := loadMarkets(*dataDir, *provider, *coin, *coins, *universePath, *top, *interval, core.AssetClass(*class), *oi)
	if err != nil {
		log.Fatal(err)
	}
	names := make([]string, 0, len(markets))
	for _, m := range markets {
		names = append(names, m.MarketID)
	}

	cfg := walkforward.Config{
		Class:   core.AssetClass(*class),
		Balance: *balance,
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
		Objective:        walkforward.Objective{DDPenalty: *ddPenalty, TurnoverPenalty: *turnoverPenalty},
		BetaAdjust:       *betaAdjust,
		VolNormalize:     *volNormalize && len(markets) > 1,
	}
	switch *gridKind {
	case "trend":
		cfg.Grid = walkforward.TrendGridFor(*interval)
	case "fx":
		cfg.Grid = walkforward.FXGrid()
	case "tsmf":
		cfg.Grid = walkforward.TSMFilterGrid()
	}

	started := time.Now()
	entries, warm, err := validate.PooledSweep(markets, cfg)
	if err != nil {
		log.Fatal(err)
	}
	grid := len(entries)
	adj := "raw returns"
	if *betaAdjust {
		adj = "beta-adjusted (alpha only)"
	}
	fmt.Printf("gate          %d markets pooled [%s]\n", len(markets), strings.Join(names, " "))
	fmt.Printf("              %s  warmup %d bars  grid=%d  %s  (%.1fs)\n", *interval, warm, grid, adj, time.Since(started).Seconds())

	matrix := make([][]float64, grid)
	srs := make([]float64, grid)
	for i, e := range entries {
		matrix[i] = validate.BlockSums(e.Result.BarReturns, *blocks)
		srs[i] = validate.SharpeNonAnnual(e.Result.BarReturns)
	}
	pbo, err := validate.PBO(matrix)
	if err != nil {
		log.Fatal(err)
	}

	best := validate.BestEntry(entries)
	sr := validate.SharpeNonAnnual(best.Result.BarReturns)
	_, _, skew, kurt := validate.Moments(best.Result.BarReturns)
	_, srSD, _, _ := validate.Moments(srs)
	sr0 := validate.ExpectedMaxSharpe(srSD*srSD, grid)
	dsr := validate.DeflatedSharpe(sr, sr0, skew, kurt, len(best.Result.BarReturns))

	fmt.Printf("\nbest config   %s\n", best.Params)
	fmt.Printf("              ret %+.2f%%  dd %.2f%%  sharpe(ann) %.2f  fills %d  turnover %.1fx\n",
		best.Result.NetReturnPct, best.Result.MaxDDPct, best.Result.SharpeAnnual, best.Result.Fills, best.Result.Turnover)
	fmt.Printf("\nPBO           %.3f  (%d splits, mean logit %+.2f)   want < 0.20\n", pbo.PBO, pbo.Combos, pbo.MeanLogit)
	fmt.Printf("DSR           %.3f  (SR %.4f vs noise-max %.4f over %d trials)   want > 0.95\n", dsr, sr, sr0, grid)

	beat := 0
	if *nullRuns > 0 {
		fmt.Printf("\nnull audit    (%d shuffled-return replicas)\n", *nullRuns)
		rng := rand.New(rand.NewSource(*seed))
		for r := 0; r < *nullRuns; r++ {
			nullMarkets := make([]validate.MarketData, len(markets))
			for i, m := range markets {
				nullMarkets[i] = m
				nullMarkets[i].Candles = validate.NullCandles(m.Candles, rng)
			}
			nullEntries, _, err := validate.PooledSweep(nullMarkets, cfg)
			if err != nil {
				log.Fatal(err)
			}
			nb := validate.BestEntry(nullEntries)
			marker := ""
			if nb.Score >= best.Score {
				beat++
				marker = "  <-- null >= real: no distinguishable edge"
			}
			fmt.Printf("  null %d      best score %+.3f  ret %+.2f%%  sharpe %.2f  (%s)%s\n",
				r+1, nb.Score, nb.Result.NetReturnPct, nb.Result.SharpeAnnual, nb.Params, marker)
		}
		fmt.Printf("  real          best score %+.3f\n", best.Score)
		fmt.Printf("  nulls >= real: %d of %d   want 0\n", beat, *nullRuns)
	}

	fmt.Println("\nverdict:")
	pass := true
	if pbo.PBO >= 0.20 {
		fmt.Println("  FAIL  PBO too high: the in-sample best config routinely underperforms OOS")
		pass = false
	}
	if dsr <= 0.95 {
		fmt.Println("  FAIL  DSR: observed Sharpe is explainable by selection over the grid")
		pass = false
	}
	if beat > 0 {
		fmt.Println("  FAIL  null audit: shuffled data matched or beat the real edge")
		pass = false
	}
	if pass {
		fmt.Println("  PASS  statistical gates cleared (still confirm on a held-out walk-forward segment)")
	}
}

func loadMarkets(dataDir, provider, coin, coinsCSV, universePath string, top int, interval string, class core.AssetClass, oi float64) ([]validate.MarketData, error) {
	type target struct {
		provider, coin string
		class          core.AssetClass
		oi             float64
	}
	var targets []target
	switch {
	case universePath != "":
		entries, err := config.LoadUniverse(universePath)
		if err != nil {
			return nil, err
		}
		if top > 0 && len(entries) > top {
			entries = entries[:top]
		}
		for _, e := range entries {
			targets = append(targets, target{e.Provider, e.Coin, e.Class, e.OpenInterestUsd})
		}
	case coinsCSV != "":
		for _, c := range strings.Split(coinsCSV, ",") {
			targets = append(targets, target{provider, strings.TrimSpace(c), class, oi})
		}
	default:
		targets = append(targets, target{provider, coin, class, oi})
	}
	var out []validate.MarketData
	minBlocksBars := 0
	for _, t := range targets {
		candles, err := store.ReadCandles(dataDir, t.provider, t.coin, interval)
		if err != nil || len(candles) == 0 {
			log.Printf("skipping %s|%s: no %s candles", t.provider, t.coin, interval)
			continue
		}
		out = append(out, validate.MarketData{
			MarketID:     t.provider + "|" + t.coin,
			Class:        t.class,
			OpenInterest: t.oi,
			Candles:      candles,
		})
		if minBlocksBars == 0 || len(candles) < minBlocksBars {
			minBlocksBars = len(candles)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no markets with journaled %s candles", interval)
	}
	return out, nil
}
