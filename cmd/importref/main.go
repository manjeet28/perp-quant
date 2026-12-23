package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	ossignal "os/signal"
	"strings"
	"syscall"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/store"
)

// importref pulls reference history (futures/index/FX) from the Yahoo Finance
// chart API into the journal under the platform market layout, for signal
// research. Execution modeling still uses platform candles. -as routes a
// symbol to its own series, which keeps a real exchange feed from being
// merged into a synthetic one.
var refMap = map[string]struct {
	Provider string
	Coin     string
}{
	"GC=F":     {"hyperliquid", "xyz:GOLD"},
	"SI=F":     {"hyperliquid", "xyz:SILVER"},
	"BZ=F":     {"hyperliquid", "xyz:BRENTOIL"},
	"ES=F":     {"hyperliquid", "xyz:SP500"},
	"NQ=F":     {"hyperliquid", "xyz:XYZ100"},
	"^N225":    {"hyperliquid", "xyz:JP225"},
	"EURUSD=X": {"lighter", "EURUSD"},
	"USDJPY=X": {"lighter", "USDJPY"},
	// macro driver series for the auto-bias engine
	"DX-Y.NYB": {"ref", "DXY"},
	"^TNX":     {"ref", "US10Y"},
	"^FVX":     {"ref", "US05Y"},
	"^IRX":     {"ref", "US3M"},
	"CL=F":     {"ref", "WTI"},
	"^VIX":     {"ref", "VIX"},
	// CME gold, kept separate from the hyperliquid synthetic so VWAP and
	// microstructure work sees real exchange volume.
	"MGC=F": {"cme", "MGC"},
}

// yahooIntervals maps a Yahoo interval to the journal interval and bar length.
// Yahoo caps history per interval: 1m 7d, 5m/15m/30m 60d, 60m 730d.
var yahooIntervals = map[string]struct {
	Journal string
	BarMs   int64
}{
	"1d":  {"1d", 86_400_000},
	"60m": {"1h", 3_600_000},
	"30m": {"30m", 1_800_000},
	"15m": {"15m", 900_000},
	"5m":  {"5m", 300_000},
}

func main() {
	symbolsCSV := flag.String("symbols", "", "comma-separated Yahoo symbols (default: all mapped)")
	rng := flag.String("range", "25y", "Yahoo range")
	yInterval := flag.String("yinterval", "1d", "Yahoo interval: 1d|60m")
	dataDir := flag.String("data", "data", "journal root")
	as := flag.String("as", "", "override the series for every symbol, as provider|coin")
	flag.Parse()

	spec, ok := yahooIntervals[*yInterval]
	if !ok {
		log.Fatalf("unsupported -yinterval %q", *yInterval)
	}
	journalInterval, barMs := spec.Journal, spec.BarMs

	var override *struct{ Provider, Coin string }
	if *as != "" {
		prov, coin, found := strings.Cut(*as, "|")
		if !found || prov == "" || coin == "" {
			log.Fatalf("-as %q: want provider|coin", *as)
		}
		override = &struct{ Provider, Coin string }{prov, coin}
	}

	symbols := make([]string, 0, len(refMap))
	if *symbolsCSV != "" {
		for _, s := range strings.Split(*symbolsCSV, ",") {
			symbols = append(symbols, strings.TrimSpace(s))
		}
	} else {
		for s := range refMap {
			symbols = append(symbols, s)
		}
	}

	ctx, cancel := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	journal := store.NewMonthlyJournal(*dataDir, "yf")
	defer journal.Close()
	client := &http.Client{Timeout: 45 * time.Second}

	for _, sym := range symbols {
		target, ok := refMap[sym]
		if override != nil {
			target, ok = struct {
				Provider string
				Coin     string
			}{override.Provider, override.Coin}, true
		}
		if !ok {
			log.Printf("%s: no platform mapping, skipping", sym)
			continue
		}
		n, first, err := importSymbol(ctx, client, journal, sym, target.Provider, target.Coin, *rng, *yInterval, journalInterval, barMs)
		if err != nil {
			log.Printf("%s: %v", sym, err)
			continue
		}
		log.Printf("%s -> %s|%s: %d %s candles from %s", sym, target.Provider, target.Coin, n, journalInterval,
			time.UnixMilli(first).UTC().Format("2006-01-02"))
		journal.Flush()
		time.Sleep(500 * time.Millisecond)
	}
}

type yahooChart struct {
	Chart struct {
		Result []struct {
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []*float64 `json:"open"`
					High   []*float64 `json:"high"`
					Low    []*float64 `json:"low"`
					Close  []*float64 `json:"close"`
					Volume []*float64 `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

func importSymbol(ctx context.Context, client *http.Client, journal *store.Journal, symbol, provider, coin, rng, yInterval, journalInterval string, barMs int64) (int, int64, error) {
	u := "https://query1.finance.yahoo.com/v8/finance/chart/" + url.PathEscape(symbol) +
		"?interval=" + url.QueryEscape(yInterval) + "&range=" + url.QueryEscape(rng)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return 0, 0, err
	}
	if resp.StatusCode != 200 {
		return 0, 0, fmt.Errorf("http %d: %.120s", resp.StatusCode, string(body))
	}
	var chart yahooChart
	if err := json.Unmarshal(body, &chart); err != nil {
		return 0, 0, err
	}
	if chart.Chart.Error != nil {
		return 0, 0, fmt.Errorf("yahoo: %s", chart.Chart.Error.Description)
	}
	if len(chart.Chart.Result) == 0 || len(chart.Chart.Result[0].Indicators.Quote) == 0 {
		return 0, 0, fmt.Errorf("empty result")
	}
	res := chart.Chart.Result[0]
	q := res.Indicators.Quote[0]
	now := time.Now().UnixMilli()
	total := 0
	var first int64
	for i, ts := range res.Timestamp {
		if i >= len(q.Close) || q.Close[i] == nil || q.Open[i] == nil || q.High[i] == nil || q.Low[i] == nil {
			continue
		}
		open := time.Unix(ts, 0).UTC().Truncate(time.Duration(barMs) * time.Millisecond)
		c := core.Candle{
			Provider: provider, Symbol: coin, Interval: journalInterval,
			OpenTime: open.UnixMilli(), CloseTime: open.UnixMilli() + barMs,
			Open: *q.Open[i], High: *q.High[i], Low: *q.Low[i], Close: *q.Close[i],
			Final: true,
		}
		if q.Volume[i] != nil {
			c.Volume = *q.Volume[i]
		}
		if c.CloseTime > now {
			continue
		}
		if first == 0 {
			first = c.OpenTime
		}
		if err := journal.Append(c); err != nil {
			return total, first, err
		}
		total++
	}
	return total, first, nil
}
