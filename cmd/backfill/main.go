package main

import (
	"context"
	"flag"
	"log"
	"os"
	ossignal "os/signal"
	"strings"
	"syscall"
	"time"

	"perpquant/internal/backtest"
	"perpquant/internal/config"
	"perpquant/internal/fp/stream"
	"perpquant/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	intervals := flag.String("intervals", "", "comma-separated intervals (default: config intervals)")
	universePath := flag.String("universe", "", "backfill markets from a universe.json instead of the config")
	top := flag.Int("top", 0, "with -universe: only the top N entries")
	maxDays := flag.Int("max-days", 365, "how far back to attempt")
	page := flag.Int("page", 500, "candles per history request")
	pauseMs := flag.Int("pause", 300, "pause between requests (ms)")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if *universePath != "" {
		entries, err := config.LoadUniverse(*universePath)
		if err != nil {
			log.Fatal(err)
		}
		if *top > 0 && len(entries) > *top {
			entries = entries[:*top]
		}
		cfg.Markets = cfg.Markets[:0]
		for _, e := range entries {
			cfg.Markets = append(cfg.Markets, config.Market{ID: e.ID, Provider: e.Provider, Coin: e.Coin, Class: e.Class})
		}
	}
	ivs := cfg.Intervals
	if *intervals != "" {
		ivs = strings.Split(*intervals, ",")
	}
	if len(cfg.Markets) == 0 || len(ivs) == 0 {
		log.Fatal("no markets or intervals configured")
	}

	ctx, cancel := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	client, err := stream.Dial(ctx, cfg.StreamURL)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	journal := store.NewTaggedJournal(cfg.DataDir, "bf")
	defer journal.Close()

	cutoff := time.Now().Add(-time.Duration(*maxDays) * 24 * time.Hour).UnixMilli()
	for _, m := range cfg.Markets {
		for _, iv := range ivs {
			if ctx.Err() != nil {
				return
			}
			n, oldest, err := backfillSeries(ctx, client, journal, m, iv, cutoff, *page, time.Duration(*pauseMs)*time.Millisecond)
			if err != nil {
				log.Printf("%s %s: stopped after %d candles: %v", m.ID, iv, n, err)
				continue
			}
			back := ""
			if oldest > 0 {
				back = time.UnixMilli(oldest).UTC().Format("2006-01-02")
			}
			log.Printf("%s %s: %d candles back to %s", m.ID, iv, n, back)
			journal.Flush()
		}
	}
}

func backfillSeries(ctx context.Context, client *stream.Client, journal *store.Journal, m config.Market, interval string, cutoff int64, page int, pause time.Duration) (int, int64, error) {
	barMs := int64(backtest.IntervalSeconds(interval) * 1000)
	if barMs <= 0 {
		return 0, 0, nil
	}
	now := time.Now().UnixMilli()
	endTime := now
	total := 0
	var oldest int64
	retries := 0
	for {
		if ctx.Err() != nil {
			return total, oldest, ctx.Err()
		}
		reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		candles, err := client.CandleHistory(reqCtx, stream.HistoryRequest{
			Provider: m.Provider, Symbol: m.Coin, Interval: interval, Limit: page, EndTime: endTime,
		})
		cancel()
		if err != nil {
			retries++
			if retries > 3 {
				return total, oldest, err
			}
			time.Sleep(time.Duration(retries) * 2 * time.Second)
			continue
		}
		retries = 0
		if len(candles) == 0 {
			return total, oldest, nil
		}
		minOpen := int64(1<<62 - 1)
		for _, c := range candles {
			if c.OpenTime < minOpen {
				minOpen = c.OpenTime
			}
			if !c.IsFinal && c.CloseTime > now {
				continue
			}
			cc := c.Core()
			cc.Final = true
			if err := journal.Append(cc); err != nil {
				return total, oldest, err
			}
			total++
		}
		oldest = minOpen
		if minOpen <= cutoff || minOpen <= 0 {
			return total, oldest, nil
		}
		next := minOpen - 1
		if next >= endTime {
			return total, oldest, nil
		}
		endTime = next
		time.Sleep(pause)
	}
}
