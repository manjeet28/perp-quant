package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"

	"perpquant/internal/mlgate"
	"perpquant/internal/store"
)

// metatrain builds the meta-labeling dataset by replaying tsmb entries over
// journaled history, validates with blocked time CV + embargo, and writes
// the logistic gate model. One pre-registered feature set and signal config
// = one trial in the DSR ledger.
func main() {
	dataDir := flag.String("data", "data", "journal root")
	coins := flag.String("coins", "BTCUSDT", "comma-separated venue symbols (pooled)")
	interval := flag.String("interval", "1h", "candle interval")
	tsmN := flag.Int("tsm-n", 168, "TSM lookback")
	threshold := flag.Float64("tsm-threshold", 0.25, "t-stat deadband")
	costRT := flag.Float64("cost", 0.0008, "round-trip cost fraction")
	swapDay := flag.Float64("swap", 0.0003, "swap cost per day held")
	folds := flag.Int("folds", 6, "CV blocks")
	embargoH := flag.Int("embargo", 168, "embargo hours around test blocks")
	outPath := flag.String("out", "data/metagate.json", "model output")
	flag.Parse()

	var events []event

	for _, coin := range strings.Split(*coins, ",") {
		coin = strings.TrimSpace(coin)
		if coin == "" {
			continue
		}
		candles, err := store.ReadCandles(*dataDir, "binance", coin, *interval)
		if err != nil || len(candles) == 0 {
			log.Fatalf("candles %s: %v", coin, err)
		}
		funding := loadFunding(fmt.Sprintf("%s/binance/%s/funding.bv.ndjson.gz", *dataDir, coin))
		fs := mlgate.NewFeatureState()
		fi := 0

		var rets []float64
		prevClose := 0.0
		state := 0.0
		entryPx, entryT := 0.0, int64(0)
		var entryX []float64

		for _, c := range candles {
			if !c.Final || c.Close <= 0 {
				continue
			}
			for fi < len(funding) && funding[fi].t <= c.CloseTime {
				fs.PushFunding(funding[fi].t, funding[fi].r)
				fi++
			}
			if prevClose > 0 {
				rets = append(rets, math.Log(c.Close/prevClose))
				if len(rets) > *tsmN {
					rets = rets[1:]
				}
			}
			prevClose = c.Close
			fs.PushClose(c.CloseTime, c.Close)
			if len(rets) < *tsmN {
				continue
			}
			m, sd := meanSD(rets)
			t := 0.0
			if sd > 0 {
				t = m / (sd / math.Sqrt(float64(len(rets))))
			}
			s := 0.0
			if t > *threshold {
				s = 1
			} else if t < -*threshold {
				s = -1
			}
			if s != state {
				if state != 0 && entryPx > 0 {
					days := float64(c.CloseTime-entryT) / 86_400_000
					net := state*(c.Close/entryPx-1) - *costRT - *swapDay*days
					if entryX != nil {
						events = append(events, event{t: entryT, coin: coin, x: entryX, net: net})
					}
				}
				if s != 0 {
					entryPx, entryT = c.Close, c.CloseTime
					if x, ok := fs.Vector(s); ok {
						entryX = x
					} else {
						entryX = nil
					}
				}
				state = s
			}
		}
	}
	sort.Slice(events, func(i, k int) bool { return events[i].t < events[k].t })
	if len(events) < 60 {
		log.Fatalf("only %d entry events; not enough to train", len(events))
	}
	wins := 0
	for _, e := range events {
		if e.net > 0 {
			wins++
		}
	}
	fmt.Printf("dataset: %d entries from %s, base win rate %.1f%%, mean net %.2fbps\n",
		len(events), *coins, 100*float64(wins)/float64(len(events)), 1e4*meanNet(events, nil))

	// blocked CV with embargo
	embargoMs := int64(*embargoH) * 3_600_000
	block := len(events) / *folds
	var aucs []float64
	baseSum, gateSum, gateW := 0.0, 0.0, 0.0
	for k := 0; k < *folds; k++ {
		lo, hi := k*block, (k+1)*block
		if k == *folds-1 {
			hi = len(events)
		}
		tLo, tHi := events[lo].t, events[hi-1].t
		var trX [][]float64
		var trY []int
		var trNet []float64
		for i, e := range events {
			if i >= lo && i < hi {
				continue
			}
			if e.t >= tLo-embargoMs && e.t <= tHi+embargoMs {
				continue
			}
			trX = append(trX, e.x)
			trY = append(trY, label(e.net))
			trNet = append(trNet, e.net)
		}
		model, err := mlgate.Train(mlgate.FeatureNames, trX, trY, 0.01, 3000, 0.5)
		if err != nil {
			log.Fatal(err)
		}
		trProbs := make([]float64, len(trX))
		for i := range trX {
			trProbs[i] = model.Predict(trX[i])
		}
		model.SkipBelow = percentile(trProbs, 0.30)
		model.HalfBelow = percentile(trProbs, 0.60)

		var teProbs []float64
		var teY []int
		for i := lo; i < hi; i++ {
			p := model.Predict(events[i].x)
			teProbs = append(teProbs, p)
			teY = append(teY, label(events[i].net))
			baseSum += events[i].net
			mult := model.Mult(p)
			gateSum += events[i].net * mult
			gateW += mult
		}
		auc := mlgate.AUC(teProbs, teY)
		aucs = append(aucs, auc)
		fmt.Printf("fold %d: train %d test %d  AUC %.3f\n", k+1, len(trX), hi-lo, auc)
	}
	meanAUC, sdAUC := meanSD(aucs)
	nTest := float64(len(events))
	fmt.Printf("CV AUC %.3f ± %.3f | untgated mean net %.2fbps | gated mean net %.2fbps (kept %.0f%% of exposure)\n",
		meanAUC, sdAUC, 1e4*baseSum/nTest, 1e4*gateSum/math.Max(gateW, 1), 100*gateW/nTest)

	final, err := mlgate.Train(mlgate.FeatureNames, allX(events), allY(events), 0.01, 3000, 0.5)
	if err != nil {
		log.Fatal(err)
	}
	probs := make([]float64, len(events))
	for i, e := range events {
		probs[i] = final.Predict(e.x)
	}
	final.SkipBelow = percentile(probs, 0.30)
	final.HalfBelow = percentile(probs, 0.60)
	if err := final.Save(*outPath); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("model -> %s (skip<%.3f, half<%.3f)\n", *outPath, final.SkipBelow, final.HalfBelow)
	for i, name := range final.Features {
		fmt.Printf("  %-12s %+.3f\n", name, final.Weights[i])
	}
	if meanAUC-sdAUC < 0.5 {
		fmt.Println("VERDICT: AUC not distinguishable from coin flip — DO NOT DEPLOY this model")
	}
}

func label(net float64) int {
	if net > 0 {
		return 1
	}
	return 0
}

type fpoint struct {
	t int64
	r float64
}

func loadFunding(path string) []fpoint {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil
	}
	defer gz.Close()
	var out []fpoint
	dec := json.NewDecoder(gz)
	for {
		var row struct {
			T int64   `json:"t"`
			R float64 `json:"r"`
		}
		if dec.Decode(&row) != nil {
			break
		}
		out = append(out, fpoint{t: row.T, r: row.R})
	}
	sort.Slice(out, func(i, k int) bool { return out[i].t < out[k].t })
	return out
}

func meanSD(xs []float64) (float64, float64) {
	if len(xs) < 2 {
		return 0, 0
	}
	m := 0.0
	for _, x := range xs {
		m += x
	}
	m /= float64(len(xs))
	v := 0.0
	for _, x := range xs {
		v += (x - m) * (x - m)
	}
	return m, math.Sqrt(v / float64(len(xs)-1))
}

func percentile(xs []float64, p float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	i := int(p * float64(len(s)-1))
	return s[i]
}

func meanNet(events []event, _ any) float64 {
	sum := 0.0
	for _, e := range events {
		sum += e.net
	}
	return sum / float64(len(events))
}

type event struct {
	t    int64
	coin string
	x    []float64
	net  float64
}

func allX(events []event) [][]float64 {
	out := make([][]float64, len(events))
	for i, e := range events {
		out[i] = e.x
	}
	return out
}

func allY(events []event) []int {
	out := make([]int, len(events))
	for i, e := range events {
		out[i] = label(e.net)
	}
	return out
}
