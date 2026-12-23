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
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/store"
)

// importfunding pulls the complete Binance funding-rate history per market —
// the positioning/crowding series the platform's live feed cannot backfill.
func main() {
	universePath := flag.String("universe", "data/universe.json", "markets to import")
	dataDir := flag.String("data", "data", "journal root")
	from := flag.String("from", "2020-01-01", "start date UTC")
	flag.Parse()

	entries, err := config.LoadUniverse(*universePath)
	if err != nil {
		log.Fatal(err)
	}
	fromT, err := time.Parse("2006-01-02", *from)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	client := &http.Client{Timeout: 30 * time.Second}

	for _, e := range entries {
		if e.Provider != "binance" {
			continue
		}
		points, err := fetchAll(ctx, client, e.Coin, fromT.UnixMilli())
		if err != nil {
			log.Printf("%s: %v (got %d)", e.Coin, err, len(points))
			if len(points) == 0 {
				continue
			}
		}
		path := filepath.Join(*dataDir, e.Provider, e.Coin, "funding.bv.ndjson.gz")
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.Fatal(err)
		}
		w, err := store.NewLineWriter(path)
		if err != nil {
			log.Fatal(err)
		}
		for _, p := range points {
			if err := w.Append(p); err != nil {
				log.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			log.Fatal(err)
		}
		first := ""
		if len(points) > 0 {
			first = time.UnixMilli(points[0].Time).UTC().Format("2006-01-02")
		}
		log.Printf("%s: %d funding points from %s", e.Coin, len(points), first)
		if ctx.Err() != nil {
			return
		}
	}
}

func fetchAll(ctx context.Context, client *http.Client, symbol string, fromMs int64) ([]store.FundingPoint, error) {
	var out []store.FundingPoint
	cursor := fromMs
	now := time.Now().UnixMilli()
	for cursor < now {
		q := url.Values{
			"symbol":    {symbol},
			"limit":     {"1000"},
			"startTime": {strconv.FormatInt(cursor, 10)},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://fapi.binance.com/fapi/v1/fundingRate?"+q.Encode(), nil)
		if err != nil {
			return out, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return out, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			return out, err
		}
		if resp.StatusCode != 200 {
			return out, fmt.Errorf("http %d: %.120s", resp.StatusCode, string(body))
		}
		var rows []struct {
			FundingTime int64  `json:"fundingTime"`
			FundingRate string `json:"fundingRate"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return out, err
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			rate, err := strconv.ParseFloat(r.FundingRate, 64)
			if err != nil {
				continue
			}
			out = append(out, store.FundingPoint{Time: r.FundingTime, Rate: rate})
		}
		next := rows[len(rows)-1].FundingTime + 1
		if next <= cursor {
			break
		}
		cursor = next
		time.Sleep(150 * time.Millisecond)
	}
	return out, nil
}
