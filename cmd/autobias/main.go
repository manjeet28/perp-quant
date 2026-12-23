package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"sort"
	"time"

	"perpquant/internal/bias"
	"perpquant/internal/macro"
)

// autobias derives instrument biases from macro drivers (DXY, yields, oil,
// VIX) via principle-signed rules and writes the bias book the forward
// loop's bias mode executes. Manual entries in -manual always win.
// -backtest replays the rules over 20+ years of daily journals first — no
// rule ships on vibes.
func main() {
	dataDir := flag.String("data", "data", "journal root")
	out := flag.String("out", "data/bias.json", "bias book to write")
	manual := flag.String("manual", "data/bias-manual.json", "manual overrides (win over auto)")
	deadband := flag.Float64("deadband", 0.5, "|score| below this = flat")
	ttl := flag.Duration("ttl", 36*time.Hour, "entry expiry (refreshed each run)")
	loop := flag.Duration("loop", 0, "re-fetch and rewrite every interval (0 = once)")
	refresh := flag.Bool("refresh", true, "pull latest driver data via importref before computing")
	backtest := flag.Bool("backtest", false, "evaluate rule sign vs forward returns over history, then exit")
	includeUnvalidated := flag.Bool("include-unvalidated", false, "emit entries for rules the backtest refuted (research only)")
	flag.Parse()

	if *backtest {
		runBacktest(*dataDir, *deadband)
		return
	}
	for {
		if *refresh {
			cmd := exec.Command("go", "run", "./cmd/importref", "-symbols", "DX-Y.NYB,^TNX,^FVX,^IRX,CL=F,^VIX", "-range", "2y")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				log.Printf("driver refresh: %v (using journaled data)", err)
			}
		}
		drv, err := macro.LoadDrivers(*dataDir)
		if err != nil {
			log.Fatal(err)
		}
		now := time.Now()
		st := drv.StateAt(now.UnixMilli())
		entries := macro.Entries(st, now, *deadband, *ttl, *includeUnvalidated)
		if len(entries) == 0 {
			log.Fatal("drivers not warm enough to score")
		}

		// manual overrides win per market
		merged := map[string]bias.Entry{}
		for _, e := range entries {
			merged[e.Market] = e
		}
		if b, err := os.ReadFile(*manual); err == nil {
			var man []bias.Entry
			if json.Unmarshal(b, &man) == nil {
				for _, e := range man {
					e.Note = "MANUAL: " + e.Note
					merged[e.Market] = e
				}
			}
		}
		var rows []bias.Entry
		for _, e := range merged {
			rows = append(rows, e)
		}
		sort.Slice(rows, func(i, k int) bool { return rows[i].Market < rows[k].Market })
		b, _ := json.MarshalIndent(rows, "", "  ")
		tmp := *out + ".tmp"
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			log.Fatal(err)
		}
		if err := os.Rename(tmp, *out); err != nil {
			log.Fatal(err)
		}
		for _, e := range rows {
			dir := "flat"
			if e.Dir > 0 {
				dir = "LONG"
			} else if e.Dir < 0 {
				dir = "SHORT"
			}
			log.Printf("%-24s %-5s w %.2f  %s", e.Market, dir, e.Weight, e.Note)
		}
		if *loop <= 0 {
			return
		}
		time.Sleep(*loop)
	}
}

// runBacktest scores every day in history and reports the information
// coefficient of the rule score vs the instrument's forward 5d return,
// full-sample and post-2020.
func runBacktest(dataDir string, deadband float64) {
	drv, err := macro.LoadDrivers(dataDir)
	if err != nil {
		log.Fatal(err)
	}
	targets := map[string][2]string{
		"hyperliquid|xyz:GOLD":   {"hyperliquid", "xyz:GOLD"},
		"hyperliquid|xyz:SILVER": {"hyperliquid", "xyz:SILVER"},
		"hyperliquid|xyz:SP500":  {"hyperliquid", "xyz:SP500"},
		"lighter|EURUSD":         {"lighter", "EURUSD"},
		"lighter|USDJPY":         {"lighter", "USDJPY"},
		"binance|CLUSDT":         {"ref", "WTI"},
	}
	cut := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	for _, r := range macro.Rules {
		tgt, ok := targets[r.Market]
		if !ok {
			continue
		}
		px, err := macro.LoadSeries(dataDir, tgt[0], tgt[1])
		if err != nil {
			log.Printf("%s: %v", r.Market, err)
			continue
		}
		var full, recent [][2]float64
		for i := 300; i < len(px.T)-5; i++ {
			st := drv.StateAt(px.T[i])
			if !st.OK {
				continue
			}
			score := r.Score(st)
			if math.Abs(score) < deadband {
				continue
			}
			fwd := px.C[i+5]/px.C[i] - 1
			full = append(full, [2]float64{score, fwd})
			if px.T[i] >= cut {
				recent = append(recent, [2]float64{score, fwd})
			}
		}
		rep := func(name string, xs [][2]float64) {
			if len(xs) < 100 {
				fmt.Printf("  %s: n=%d too few\n", name, len(xs))
				return
			}
			hit, sum := 0, 0.0
			var a, b []float64
			for _, p := range xs {
				if (p[0] > 0) == (p[1] > 0) {
					hit++
				}
				dir := 1.0
				if p[0] < 0 {
					dir = -1
				}
				sum += dir * p[1]
				a = append(a, p[0])
				b = append(b, p[1])
			}
			ic := corr(a, b)
			fmt.Printf("  %s: n=%5d  hit %.1f%%  mean 5d ret in bias dir %+.3f%%  IC %+.3f\n",
				name, len(xs), 100*float64(hit)/float64(len(xs)), 100*sum/float64(len(xs)), ic)
		}
		fmt.Printf("%s\n", r.Market)
		rep("full ", full)
		rep("2020+", recent)
	}

}

func corr(x, y []float64) float64 {
	n := float64(len(x))
	var sx, sy float64
	for i := range x {
		sx += x[i]
		sy += y[i]
	}
	mx, my := sx/n, sy/n
	var cxy, cxx, cyy float64
	for i := range x {
		cxy += (x[i] - mx) * (y[i] - my)
		cxx += (x[i] - mx) * (x[i] - mx)
		cyy += (y[i] - my) * (y[i] - my)
	}
	if cxx == 0 || cyy == 0 {
		return 0
	}
	return cxy / math.Sqrt(cxx*cyy)
}
