package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/core"
	"perpquant/internal/execsim"
	"perpquant/internal/fp"
)

type universeEntry struct {
	ID              string          `json:"id"`
	Class           core.AssetClass `json:"class"`
	OpenInterestUsd float64         `json:"open_interest_usd"`
}

type sample struct {
	Account   string  `json:"account"`
	SettledAt int64   `json:"settled_at"`
	Market    string  `json:"market"`
	Context   string  `json:"context"`
	Type      string  `json:"type"`
	Side      string  `json:"side"`
	Size      float64 `json:"size"`
	Notional  float64 `json:"notional"`
	Mid       float64 `json:"mid"`
	Fill      float64 `json:"fill"`
	Trigger   float64 `json:"trigger,omitempty"`
	Entry     float64 `json:"entry,omitempty"`
	SlipBps   float64 `json:"slip_bps"`
	PredBps   float64 `json:"pred_bps"`
	FeeBps    float64 `json:"fee_bps"`
	PredFee   float64 `json:"pred_fee_bps"`
	LatencyS  float64 `json:"latency_s"`
	Hour      int     `json:"hour_utc"`
}

func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	acctNum := flag.String("account", "", "account number to analyze (default: first)")
	all := flag.Bool("all", false, "analyze every account the key can see")
	jsonOut := flag.String("json", "", "write raw fills + positions to this file")
	csvOut := flag.String("csv", "", "write per-fill samples to this file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	key, err := cfg.APIKey()
	if err != nil {
		log.Fatal(err)
	}
	api := fp.NewClient(cfg.BaseURL, key)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	accounts, err := api.ListAccounts(ctx)
	if err != nil {
		log.Fatal(err)
	}
	var targets []fp.Account
	for _, a := range accounts {
		switch {
		case *all:
			targets = append(targets, a)
		case *acctNum == "" && len(targets) == 0:
			targets = append(targets, a)
		case a.AccountNumber == *acctNum:
			targets = append(targets, a)
		}
	}
	if len(targets) == 0 {
		log.Fatalf("account %q not found among %d", *acctNum, len(accounts))
	}

	spec := loadSpecs(cfg.DataDir+"/universe.json", "universes/tradfi.json")
	var samples []sample
	raw := map[string]any{}
	for _, acct := range targets {
		full, err := api.GetAccount(ctx, acct.ID)
		if err != nil {
			log.Fatal(err)
		}
		fills, err := api.AllFills(ctx, acct.ID)
		if err != nil {
			log.Fatalf("fills %s: %v", full.AccountNumber, err)
		}
		sort.Slice(fills, func(i, j int) bool { return fills[i].SettledAt < fills[j].SettledAt })
		open, _ := api.ListPositions(ctx, acct.ID, "open")
		closed, _ := api.ListPositions(ctx, acct.ID, "closed")

		fmt.Printf("\n=== #%s %s/%s  start %.2f  balance %.2f", full.AccountNumber, full.Stage, full.Status, full.StartingBalance, full.Balance)
		if full.Risk != nil && full.Risk.Equity != nil {
			fmt.Printf("  equity %.2f", *full.Risk.Equity)
		}
		fmt.Printf("\n%d fills, %d open / %d closed positions\n\n", len(fills), len(open), len(closed))

		acctSamples := analyze(full.AccountNumber, fills, closed, spec)
		printFills(acctSamples)
		samples = append(samples, acctSamples...)
		printPositions(open, closed)
		raw[full.AccountNumber] = map[string]any{"account": full, "fills": fills, "open": open, "closed": closed}
	}

	taking := samples[:0:0]
	for _, s := range samples {
		if s.Type != "limit" {
			taking = append(taking, s)
		}
	}
	fmt.Printf("\n\n########## POOLED: %d taking fills (%d limit fills excluded) ##########\n", len(taking), len(samples)-len(taking))
	deviationStats(taking)
	fmt.Println()
	groupBy("order type", taking, func(s sample) string { return s.Type })
	fmt.Println()
	groupBy("market", taking, func(s sample) string { return s.Market })
	fmt.Println()
	groupBy("context", taking, func(s sample) string { return s.Context })
	fmt.Println()
	groupBy("hour UTC", taking, func(s sample) string { return fmt.Sprintf("%02d", s.Hour) })
	fmt.Println()
	stopOvershoot(taking)

	if *jsonOut != "" {
		blob, _ := json.MarshalIndent(raw, "", "  ")
		if err := os.WriteFile(*jsonOut, blob, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("\nwrote %s\n", *jsonOut)
	}
	if *csvOut != "" {
		writeCSV(*csvOut, samples)
		fmt.Printf("wrote %s\n", *csvOut)
	}
}

func analyze(acctNum string, fills []fp.Order, closed []fp.Position, spec map[string]universeEntry) []sample {
	out := make([]sample, 0, len(fills))
	for _, f := range fills {
		size := f.FilledSize
		if size == 0 {
			size = f.Size
		}
		notional := f.Notional
		if notional == 0 {
			notional = size * f.FillPrice
		}
		sp := spec[f.MarketID]
		if sp.Class == "" {
			sp.Class = classOf(f.MarketID)
		}
		s := sample{
			Account: acctNum, SettledAt: int64(f.SettledAt), Market: f.MarketID,
			Context: contextOf(f), Type: f.Type, Side: f.Side, Size: size, Notional: notional,
			Mid: f.ExpectedPrice, Fill: f.FillPrice, Trigger: f.TriggerPrice,
			PredBps: execsim.SlippageBps(sp.Class, notional, sp.OpenInterestUsd),
			PredFee: execsim.FeeBps(sp.Class),
			SlipBps: math.NaN(), FeeBps: math.NaN(),
			LatencyS: (f.SettledAt - f.RequestedAt) / 1000,
			Hour:     time.UnixMilli(int64(f.SettledAt)).UTC().Hour(),
		}
		if f.ExpectedPrice > 0 && f.FillPrice > 0 {
			s.SlipBps = adverse(f.Side, (f.FillPrice-f.ExpectedPrice)/f.ExpectedPrice*1e4)
		}
		if notional > 0 {
			s.FeeBps = f.Fee / notional * 1e4
		}
		if f.TriggerPrice > 0 {
			s.Entry = entryOf(closed, f)
		}
		out = append(out, s)
	}
	return out
}

func printFills(ss []sample) {
	fmt.Printf("%-17s %-14s %-16s %-4s %10s %11s %11s %8s %7s %7s %6s\n",
		"settled(UTC)", "context", "market", "side", "notional", "mid", "fill", "slip", "pred", "dev", "lat_s")
	for _, s := range ss {
		fmt.Printf("%-17s %-14s %-16s %-4s %10.0f %11.5g %11.5g %8.3f %7.2f %7.3f %6.1f\n",
			time.UnixMilli(s.SettledAt).UTC().Format("01-02 15:04:05"), s.Context, s.Market, s.Side,
			s.Notional, s.Mid, s.Fill, s.SlipBps, s.PredBps, s.SlipBps-s.PredBps, s.LatencyS)
	}
}

func printPositions(open, closed []fp.Position) {
	if len(closed) > 0 {
		fmt.Println("\nclosed positions:")
		for _, p := range closed {
			fmt.Printf("  %-16s %-5s %12.4f entry %10.4f exit %10.4f pnl %9.2f fees %8.2f swap %7.2f  %s -> %s\n",
				p.MarketID, p.Side, p.Size, p.EntryPrice, p.ExitPrice, p.RealizedPnl, p.Fees, p.Funding,
				time.UnixMilli(int64(p.OpenedAt)).UTC().Format("01-02 15:04"),
				time.UnixMilli(int64(p.ClosedAt)).UTC().Format("01-02 15:04"))
		}
	}
	for _, p := range open {
		fmt.Printf("  OPEN %-16s %-5s %12.4f entry %10.4f  opened %s\n", p.MarketID, p.Side, p.Size, p.EntryPrice,
			time.UnixMilli(int64(p.OpenedAt)).UTC().Format("01-02 15:04"))
	}
}

func deviationStats(ss []sample) {
	var slip, dev, fee, feeDev []float64
	var totFee, totNotional float64
	for _, s := range ss {
		if !math.IsNaN(s.SlipBps) {
			slip = append(slip, s.SlipBps)
			dev = append(dev, s.SlipBps-s.PredBps)
		}
		if !math.IsNaN(s.FeeBps) {
			fee = append(fee, s.FeeBps)
			feeDev = append(feeDev, s.FeeBps-s.PredFee)
		}
		totNotional += s.Notional
		totFee += s.FeeBps / 1e4 * s.Notional
	}
	report("realized slippage (bps)", slip)
	report("realized - predicted slippage (bps)", dev)
	report("realized fee (bps)", fee)
	report("realized - predicted fee (bps)", feeDev)
	fmt.Printf("%-38s %.0f notional, %.2f fees (%.3f bps)\n", "totals", totNotional, totFee, safeDiv(totFee, totNotional)*1e4)
}

func groupBy(label string, ss []sample, keyOf func(sample) string) {
	keys := map[string][]sample{}
	var order []string
	for _, s := range ss {
		k := keyOf(s)
		if _, ok := keys[k]; !ok {
			order = append(order, k)
		}
		keys[k] = append(keys[k], s)
	}
	sort.Strings(order)
	fmt.Printf("--- slippage by %s (bps) ---\n", label)
	fmt.Printf("%-16s %4s %9s %9s %9s %9s %11s\n", label, "n", "mean", "median", "sd", "pred", "mean dev")
	for _, k := range order {
		var xs, pred []float64
		for _, s := range keys[k] {
			if !math.IsNaN(s.SlipBps) {
				xs = append(xs, s.SlipBps)
				pred = append(pred, s.PredBps)
			}
		}
		if len(xs) == 0 {
			continue
		}
		m, sd := meanSd(xs)
		pm, _ := meanSd(pred)
		fmt.Printf("%-16s %4d %9.3f %9.3f %9.3f %9.3f %11.3f\n", k, len(xs), m, median(xs), sd, pm, m-pm)
	}
}

func stopOvershoot(ss []sample) {
	fmt.Println("--- server-side stop fills: overshoot vs trigger ---")
	fmt.Printf("%-17s %-16s %-4s %10s %11s %11s %10s %9s %9s\n",
		"settled(UTC)", "market", "side", "notional", "trigger", "fill", "over_bps", "stop_bps", "over/stop")
	var overBps, frac []float64
	for _, s := range ss {
		if s.Trigger <= 0 || s.Fill <= 0 {
			continue
		}
		ov := adverse(s.Side, (s.Fill-s.Trigger)/s.Trigger*1e4)
		stopBps := math.NaN()
		ratio := math.NaN()
		if s.Entry > 0 {
			stopBps = math.Abs(s.Trigger-s.Entry) / s.Entry * 1e4
			if stopBps > 0 {
				ratio = ov / stopBps
			}
		}
		fmt.Printf("%-17s %-16s %-4s %10.0f %11.5g %11.5g %10.3f %9.2f %9.4f\n",
			time.UnixMilli(s.SettledAt).UTC().Format("01-02 15:04:05"), s.Market, s.Side, s.Notional,
			s.Trigger, s.Fill, ov, stopBps, ratio)
		overBps = append(overBps, ov)
		if !math.IsNaN(ratio) {
			frac = append(frac, ratio)
		}
	}
	fmt.Println()
	report("stop overshoot (bps)", overBps)
	report("stop overshoot / stop distance", frac)
}

func contextOf(f fp.Order) string {
	switch {
	case f.Type == "stop_market" || f.TriggerPrice > 0:
		return "server-stop"
	case strings.Contains(f.ClientOrderID, "ordertest"):
		return "ordertest"
	case strings.HasPrefix(f.ClientOrderID, "pq:") && f.ReduceOnly:
		return "rebalance-out"
	case strings.HasPrefix(f.ClientOrderID, "pq:"):
		return "rebalance-in"
	case f.ReduceOnly:
		return "flatten/manual"
	default:
		return "manual"
	}
}

func classOf(marketID string) core.AssetClass {
	switch {
	case strings.HasPrefix(marketID, "lighter|"):
		return core.Forex
	case strings.Contains(marketID, "|xyz:"):
		return core.Index
	default:
		return core.Crypto
	}
}

func entryOf(closed []fp.Position, f fp.Order) float64 {
	best, bestGap := 0.0, math.MaxFloat64
	for _, p := range closed {
		if p.MarketID != f.MarketID || p.ClosedAt == 0 {
			continue
		}
		gap := math.Abs(p.ClosedAt - f.SettledAt)
		if gap < bestGap {
			best, bestGap = p.EntryPrice, gap
		}
	}
	if bestGap > 10_000 {
		return 0
	}
	return best
}

func adverse(side string, bps float64) float64 {
	if side == "sell" {
		return -bps
	}
	return bps
}

func loadSpecs(paths ...string) map[string]universeEntry {
	out := map[string]universeEntry{}
	for _, p := range paths {
		blob, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var entries []universeEntry
		if json.Unmarshal(blob, &entries) != nil {
			continue
		}
		for _, e := range entries {
			if e.Class == "" {
				e.Class = classOf(e.ID)
			}
			out[e.ID] = e
		}
	}
	return out
}

func report(label string, xs []float64) {
	if len(xs) == 0 {
		fmt.Printf("%-38s no samples\n", label)
		return
	}
	mean, sd := meanSd(xs)
	sorted := append([]float64(nil), xs...)
	sort.Float64s(sorted)
	fmt.Printf("%-38s n=%-3d mean %+.3f  median %+.3f  sd %.3f  min %+.3f  max %+.3f\n",
		label, len(xs), mean, median(xs), sd, sorted[0], sorted[len(sorted)-1])
}

func meanSd(xs []float64) (float64, float64) {
	if len(xs) == 0 {
		return math.NaN(), math.NaN()
	}
	var sum float64
	for _, x := range xs {
		sum += x
	}
	mean := sum / float64(len(xs))
	var ss float64
	for _, x := range xs {
		ss += (x - mean) * (x - mean)
	}
	sd := 0.0
	if len(xs) > 1 {
		sd = math.Sqrt(ss / float64(len(xs)-1))
	}
	return mean, sd
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func writeCSV(path string, ss []sample) {
	var b strings.Builder
	b.WriteString("account,settled_utc,market,context,type,side,size,notional,mid,fill,trigger,entry,slip_bps,pred_bps,fee_bps,pred_fee_bps,latency_s,hour_utc\n")
	for _, s := range ss {
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s,%g,%g,%g,%g,%g,%g,%g,%g,%g,%g,%g,%d\n",
			s.Account, time.UnixMilli(s.SettledAt).UTC().Format(time.RFC3339), s.Market, s.Context, s.Type, s.Side,
			s.Size, s.Notional, s.Mid, s.Fill, s.Trigger, s.Entry, s.SlipBps, s.PredBps, s.FeeBps, s.PredFee, s.LatencyS, s.Hour)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
}

func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}
