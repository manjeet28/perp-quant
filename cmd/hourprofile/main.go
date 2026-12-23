package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"perpquant/internal/store"
)

// hourprofile fits the hour-of-UTC-day volatility profile (post-ETF data only)
// and writes inverse-vol size multipliers: constant risk per hour of day.
func main() {
	dataDir := flag.String("data", "data", "journal root")
	coins := flag.String("coins", "BTCUSDT,ETHUSDT,SOLUSDT", "markets to pool")
	from := flag.String("from", "2024-01-01", "fit start (post-ETF regime only)")
	out := flag.String("out", "data/hourprofile.json", "output profile")
	flag.Parse()

	fromT, err := time.Parse("2006-01-02", *from)
	if err != nil {
		log.Fatal(err)
	}
	fromMs := fromT.UnixMilli()

	sumSq := [24]float64{}
	count := [24]int{}
	for _, coin := range strings.Split(*coins, ",") {
		coin = strings.TrimSpace(coin)
		candles, err := store.ReadCandles(*dataDir, "binance", coin, "1h")
		if err != nil {
			log.Fatal(err)
		}
		for i := 1; i < len(candles); i++ {
			c := candles[i]
			if c.OpenTime < fromMs || candles[i-1].Close <= 0 {
				continue
			}
			r := c.Close/candles[i-1].Close - 1
			h := time.UnixMilli(c.OpenTime).UTC().Hour()
			sumSq[h] += r * r
			count[h]++
		}
	}

	var vols [24]float64
	total, n := 0.0, 0
	for h := 0; h < 24; h++ {
		if count[h] == 0 {
			log.Fatalf("no data for hour %d", h)
		}
		vols[h] = math.Sqrt(sumSq[h] / float64(count[h]))
		total += vols[h]
		n++
	}
	mean := total / float64(n)

	var mults [24]float64
	fmt.Println("hour(UTC)  vol(bps)  rel     size-mult")
	for h := 0; h < 24; h++ {
		rel := vols[h] / mean
		mult := 1 / rel
		if mult > 1.5 {
			mult = 1.5
		}
		if mult < 0.5 {
			mult = 0.5
		}
		mults[h] = mult
		bar := strings.Repeat("#", int(rel*20))
		fmt.Printf("  %02d       %6.1f   %.2f    %.2f  %s\n", h, vols[h]*10000, rel, mult, bar)
	}

	b, _ := json.MarshalIndent(map[string]any{
		"fitted_from": *from,
		"coins":       *coins,
		"multipliers": mults,
	}, "", "  ")
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("\nwrote %s (inverse-vol size multipliers, clamped [0.5, 1.5])\n", *out)
}
