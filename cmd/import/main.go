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
	"strconv"
	"syscall"
	"time"

	"perpquant/internal/backtest"
	"perpquant/internal/config"
	"perpquant/internal/core"
	"perpquant/internal/store"
)

// import pulls deep candle history from Binance's public futures API into the
// journal under the same provider/coin layout the platform feed uses, so
// ReadCandles merges and dedupes both sources transparently.
func main() {
	universePath := flag.String("universe", "data/universe.json", "markets to import")
	symbolsCSV := flag.String("symbols", "", "override: comma-separated symbols")
	interval := flag.String("interval", "1h", "kline interval")
	from := flag.String("from", "2020-01-01", "start date UTC")
	dataDir := flag.String("data", "data", "journal root")
	pauseMs := flag.Int("pause", 250, "pause between requests (ms)")
	flag.Parse()

	var symbols []string
	if *symbolsCSV != "" {
		symbols = splitCSV(*symbolsCSV)
	} else {
		entries, err := config.LoadUniverse(*universePath)
		if err != nil {
			log.Fatal(err)
		}
		for _, e := range entries {
			if e.Provider == "binance" {
				symbols = append(symbols, e.Coin)
			}
		}
	}
	if len(symbols) == 0 {
		log.Fatal("no symbols to import")
	}
	fromT, err := time.Parse("2006-01-02", *from)
	if err != nil {
		log.Fatal(err)
	}
	barMs := int64(backtest.IntervalSeconds(*interval) * 1000)
	if barMs <= 0 {
		log.Fatalf("bad interval %q", *interval)
	}

	ctx, cancel := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	journal := store.NewMonthlyJournal(*dataDir, "bv")
	defer journal.Close()
	client := &http.Client{Timeout: 30 * time.Second}

	for _, sym := range symbols {
		n, first, err := importSymbol(ctx, client, journal, sym, *interval, fromT.UnixMilli(), barMs, time.Duration(*pauseMs)*time.Millisecond)
		if err != nil {
			log.Printf("%s: %v (imported %d)", sym, err, n)
			continue
		}
		firstStr := ""
		if first > 0 {
			firstStr = time.UnixMilli(first).UTC().Format("2006-01-02")
		}
		log.Printf("%s %s: %d candles from %s", sym, *interval, n, firstStr)
		journal.Flush()
		if ctx.Err() != nil {
			break
		}
	}
}

func importSymbol(ctx context.Context, client *http.Client, journal *store.Journal, symbol, interval string, fromMs, barMs int64, pause time.Duration) (int, int64, error) {
	cursor := fromMs
	now := time.Now().UnixMilli()
	total := 0
	var first int64
	retries := 0
	for cursor < now {
		if ctx.Err() != nil {
			return total, first, ctx.Err()
		}
		q := url.Values{
			"symbol":    {symbol},
			"interval":  {interval},
			"limit":     {"1500"},
			"startTime": {strconv.FormatInt(cursor, 10)},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://fapi.binance.com/fapi/v1/klines?"+q.Encode(), nil)
		if err != nil {
			return total, first, err
		}
		resp, err := client.Do(req)
		if err != nil {
			retries++
			if retries > 4 {
				return total, first, err
			}
			time.Sleep(time.Duration(retries) * 3 * time.Second)
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if err != nil {
			return total, first, err
		}
		if resp.StatusCode == 429 || resp.StatusCode == 418 {
			retries++
			if retries > 6 {
				return total, first, fmt.Errorf("rate limited repeatedly")
			}
			time.Sleep(time.Duration(retries) * 10 * time.Second)
			continue
		}
		if resp.StatusCode != 200 {
			return total, first, fmt.Errorf("http %d: %.120s", resp.StatusCode, string(body))
		}
		retries = 0
		var rows [][]json.RawMessage
		if err := json.Unmarshal(body, &rows); err != nil {
			return total, first, fmt.Errorf("parse: %w", err)
		}
		if len(rows) == 0 {
			cursor += 1500 * barMs
			continue
		}
		for _, row := range rows {
			c, err := rowToCandle(row, symbol, interval, barMs)
			if err != nil {
				continue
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
		var lastOpen int64
		if err := json.Unmarshal(rows[len(rows)-1][0], &lastOpen); err != nil {
			return total, first, err
		}
		next := lastOpen + barMs
		if next <= cursor {
			break
		}
		cursor = next
		time.Sleep(pause)
	}
	return total, first, nil
}

func rowToCandle(row []json.RawMessage, symbol, interval string, barMs int64) (core.Candle, error) {
	if len(row) < 6 {
		return core.Candle{}, fmt.Errorf("short row")
	}
	var openTime int64
	if err := json.Unmarshal(row[0], &openTime); err != nil {
		return core.Candle{}, err
	}
	vals := make([]float64, 5)
	for i := 1; i <= 5; i++ {
		var s string
		if err := json.Unmarshal(row[i], &s); err != nil {
			return core.Candle{}, err
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return core.Candle{}, err
		}
		vals[i-1] = f
	}
	return core.Candle{
		Provider: "binance", Symbol: symbol, Interval: interval,
		OpenTime: openTime, CloseTime: openTime + barMs,
		Open: vals[0], High: vals[1], Low: vals[2], Close: vals[3], Volume: vals[4],
		Final: true,
	}, nil
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range splitTrim(s) {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitTrim(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			p := s[start:i]
			for len(p) > 0 && p[0] == ' ' {
				p = p[1:]
			}
			for len(p) > 0 && p[len(p)-1] == ' ' {
				p = p[:len(p)-1]
			}
			out = append(out, p)
			start = i + 1
		}
	}
	return out
}
