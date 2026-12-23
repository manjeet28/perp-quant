package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/core"
	"perpquant/internal/fp"
	"perpquant/internal/fp/stream"
)

func main() {
	base := flag.String("base", "https://developers.myfundedperpetuals.com", "REST host (markets catalog is public)")
	streamURL := flag.String("stream", "wss://api-stream.myfundedperpetuals.com/v1/market-data", "market data stream")
	provider := flag.String("provider", "binance", "restrict to one provider")
	minOI := flag.Float64("min-oi", 100e6, "minimum open interest USD")
	top := flag.Int("top", 30, "keep top N by open interest")
	listen := flag.Int("listen", 12, "seconds to collect marketStats")
	out := flag.String("out", "data/universe.json", "output file")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	api := fp.NewClient(*base, "")
	markets, err := api.ListMarkets(ctx)
	if err != nil {
		log.Fatal(err)
	}
	var coins []string
	byCoin := map[string]fp.Market{}
	for _, m := range markets {
		// trading_enabled and reduce_only are omitted from the catalog when a
		// market is normally tradable; only explicit reduce_only disqualifies.
		if m.Provider != *provider || m.ReduceOnly || !strings.HasSuffix(m.Coin, "USDT") {
			continue
		}
		coins = append(coins, m.Coin)
		byCoin[m.Coin] = m
	}
	log.Printf("%d tradable %s markets in catalog", len(coins), *provider)

	client, err := stream.Dial(ctx, *streamURL)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	for i := 0; i < len(coins); i += 32 {
		end := i + 32
		if end > len(coins) {
			end = len(coins)
		}
		if _, err := client.Subscribe("marketStats", stream.SubPayload{
			Symbols: coins[i:end], Providers: []string{*provider},
		}); err != nil {
			log.Fatal(err)
		}
	}

	oi := map[string]float64{}
	deadline := time.After(time.Duration(*listen) * time.Second)
collect:
	for {
		select {
		case <-deadline:
			break collect
		case <-ctx.Done():
			break collect
		case err := <-client.Errs():
			log.Printf("stream: %v", err)
		case ev, ok := <-client.Events():
			if !ok {
				break collect
			}
			if ev.Stats != nil && ev.Stats.OpenInterestUsd != nil {
				oi[ev.Stats.Symbol] = *ev.Stats.OpenInterestUsd
			}
		}
	}
	log.Printf("open interest observed for %d markets", len(oi))

	var entries []config.UniverseEntry
	for coin, v := range oi {
		if v < *minOI {
			continue
		}
		m, ok := byCoin[coin]
		if !ok {
			continue
		}
		entries = append(entries, config.UniverseEntry{
			ID: m.MarketID, Provider: m.Provider, Coin: m.Coin,
			Class: core.Crypto, OpenInterestUsd: v,
		})
	}
	sort.Slice(entries, func(i, k int) bool { return entries[i].OpenInterestUsd > entries[k].OpenInterestUsd })
	if len(entries) > *top {
		entries = entries[:*top]
	}
	if err := config.SaveUniverse(*out, entries); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %d markets to %s\n", len(entries), *out)
	for _, e := range entries {
		fmt.Printf("  %-24s OI %8.0fM\n", e.ID, e.OpenInterestUsd/1e6)
	}
}
