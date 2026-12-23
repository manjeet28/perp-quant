package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"perpquant/internal/store"
)

// fundingstudy: does the funding rate — positioning/crowding — predict forward
// returns? Funding CARRY is dead on the platform (house swap), so this tests
// funding purely as a signal, per the BIS Crypto Carry line of work.
func main() {
	dataDir := flag.String("data", "data", "journal root")
	coins := flag.String("coins", "BTCUSDT,ETHUSDT,SOLUSDT,ZECUSDT,BNBUSDT,XRPUSDT,HYPEUSDT,DOGEUSDT,UNIUSDT,WLFIUSDT,NEARUSDT,LINKUSDT", "markets")
	lookback := flag.Int("lookback", 90, "trailing funding events for the z-score (90 = 30 days)")
	flag.Parse()

	horizons := []int{8, 24, 72}
	type obs struct {
		z   float64
		fwd map[int]float64
	}
	var pool []obs
	perMarket := map[string]int{}

	for _, coin := range strings.Split(*coins, ",") {
		coin = strings.TrimSpace(coin)
		fundings, err := store.ReadJSONL[store.FundingPoint](filepath.Join(*dataDir, "binance", coin, "funding.bv.ndjson.gz"))
		if err != nil || len(fundings) < *lookback+10 {
			log.Printf("skipping %s: %d funding points", coin, len(fundings))
			continue
		}
		sort.Slice(fundings, func(i, k int) bool { return fundings[i].Time < fundings[k].Time })
		candles, err := store.ReadCandles(*dataDir, "binance", coin, "1h")
		if err != nil || len(candles) == 0 {
			log.Printf("skipping %s: no candles", coin)
			continue
		}
		closeAt := func(ts int64) float64 {
			idx := sort.Search(len(candles), func(i int) bool { return candles[i].CloseTime >= ts })
			if idx >= len(candles) {
				return 0
			}
			return candles[idx].Close
		}
		n := 0
		for i := *lookback; i < len(fundings); i++ {
			window := fundings[i-*lookback : i]
			mean, sd := stats(window)
			if sd == 0 {
				continue
			}
			z := (fundings[i].Rate - mean) / sd
			p0 := closeAt(fundings[i].Time)
			if p0 == 0 {
				continue
			}
			o := obs{z: z, fwd: map[int]float64{}}
			ok := false
			for _, h := range horizons {
				p1 := closeAt(fundings[i].Time + int64(h)*3_600_000)
				if p1 > 0 {
					o.fwd[h] = p1/p0 - 1
					ok = true
				}
			}
			if ok {
				pool = append(pool, o)
				n++
			}
		}
		perMarket[coin] = n
	}
	if len(pool) == 0 {
		log.Fatal("no observations")
	}

	fmt.Printf("funding-as-signal study: %d observations pooled across %d markets (z over trailing %d events)\n",
		len(pool), len(perMarket), *lookback)
	fmt.Println("forward returns by funding-z quintile (Q1 = most negative funding / crowded shorts):")
	sort.Slice(pool, func(i, k int) bool { return pool[i].z < pool[k].z })
	for _, h := range horizons {
		fmt.Printf("\n%dh forward:\n", h)
		q := len(pool) / 5
		var spread [2]float64
		for b := 0; b < 5; b++ {
			lo, hi := b*q, (b+1)*q
			if b == 4 {
				hi = len(pool)
			}
			sum, cnt, ss := 0.0, 0, 0.0
			for _, o := range pool[lo:hi] {
				if v, ok := o.fwd[h]; ok {
					sum += v
					ss += v * v
					cnt++
				}
			}
			if cnt == 0 {
				continue
			}
			mean := sum / float64(cnt)
			sd := math.Sqrt(ss/float64(cnt) - mean*mean)
			tstat := mean / (sd / math.Sqrt(float64(cnt)))
			fmt.Printf("  Q%d  mean %+8.4f%%  t %+6.2f  n %d\n", b+1, mean*100, tstat, cnt)
			if b == 0 {
				spread[0] = mean
			}
			if b == 4 {
				spread[1] = mean
			}
		}
		fmt.Printf("  Q5-Q1 spread %+7.4f%%  (round-trip cost bar ~0.08%%)\n", (spread[1]-spread[0])*100)
	}
	fmt.Println("\nper-market observations:")
	for coin, n := range perMarket {
		fmt.Printf("  %-10s %d\n", coin, n)
	}
}

func stats(points []store.FundingPoint) (mean, sd float64) {
	for _, p := range points {
		mean += p.Rate
	}
	mean /= float64(len(points))
	for _, p := range points {
		sd += (p.Rate - mean) * (p.Rate - mean)
	}
	sd = math.Sqrt(sd / float64(len(points)))
	return
}
