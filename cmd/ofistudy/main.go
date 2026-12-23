package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"perpquant/internal/ofi"
	"perpquant/internal/store"
)

// ofistudy measures the boundary order-imbalance effect on our own captured
// trade tape: opening-minutes imbalance at hour boundaries vs the following
// 4h return. Re-run weekly as the OFI journals mature; the published effect
// (arXiv 2607.09426) needs hundreds of boundaries to resolve.
func main() {
	dataDir := flag.String("data", "data", "journal root")
	coins := flag.String("coins", "BTCUSDT,ETHUSDT,SOLUSDT,XRPUSDT,BNBUSDT,DOGEUSDT,LINKUSDT,ZECUSDT", "symbols")
	openMin := flag.Int("open-min", 2, "boundary opening window minutes")
	horizonH := flag.Int("horizon", 4, "forward return horizon hours")
	flag.Parse()

	var pooledX, pooledY []float64
	fmt.Printf("boundary OFI study: first %dmin imbalance at hour boundaries vs %dh forward return\n\n", *openMin, *horizonH)
	for _, coin := range strings.Split(*coins, ",") {
		coin = strings.TrimSpace(coin)
		files, _ := filepath.Glob(fmt.Sprintf("%s/binance/%s/ofi1m/*.ndjson.gz", *dataDir, coin))
		var bars []ofi.Bar
		for _, f := range files {
			rows, err := store.ReadJSONL[ofi.Bar](f)
			if err == nil {
				bars = append(bars, rows...)
			}
		}
		if len(bars) == 0 {
			continue
		}
		sort.Slice(bars, func(i, k int) bool { return bars[i].T < bars[k].T })

		var xs, ys []float64
		start := bars[0].T - bars[0].T%3_600_000 + 3_600_000
		for b := start; b < bars[len(bars)-1].T-int64(*horizonH)*3_600_000; b += 3_600_000 {
			imb, ok := ofi.BoundaryImbalance(bars, b, *openMin)
			if !ok {
				continue
			}
			p0, ok0 := ofi.PriceAt(bars, b+int64(*openMin)*60_000)
			p1, ok1 := ofi.PriceAt(bars, b+int64(*horizonH)*3_600_000)
			if !ok0 || !ok1 || p0 <= 0 {
				continue
			}
			xs = append(xs, imb)
			ys = append(ys, p1/p0-1)
		}
		if len(xs) < 10 {
			fmt.Printf("%-10s %4d boundaries — too few, keep collecting\n", coin, len(xs))
			continue
		}
		r, t := ofi.Corr(xs, ys)
		fmt.Printf("%-10s %4d boundaries  corr %+.3f  t %+0.2f\n", coin, len(xs), r, t)
		pooledX = append(pooledX, xs...)
		pooledY = append(pooledY, ys...)
	}
	if len(pooledX) > 0 {
		r, t := ofi.Corr(pooledX, pooledY)
		fmt.Printf("\npooled     %4d boundaries  corr %+.3f  t %+0.2f\n", len(pooledX), r, t)
		if len(pooledX) < 500 {
			fmt.Println("VERDICT: n < 500 — collecting; do not act on this yet")
		} else if t > 2.5 {
			fmt.Println("VERDICT: significant — worth adding as a meta-gate feature on the next retrain")
		} else {
			fmt.Println("VERDICT: not significant at current sample")
		}
	}
}
