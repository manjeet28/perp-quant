package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/fp/stream"
	"perpquant/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if len(cfg.Markets) == 0 {
		log.Fatal("no markets configured")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	journal := store.NewJournal(cfg.DataDir)
	defer journal.Close()
	statsPath := filepath.Join(cfg.DataDir, "stats", time.Now().UTC().Format("2006-01-02")+".ndjson.gz")
	stats, err := store.NewLineWriter(statsPath)
	if err != nil {
		log.Fatal(err)
	}
	defer stats.Close()

	backoffSec := 1
	for ctx.Err() == nil {
		if err := run(ctx, cfg, journal, stats); err != nil && ctx.Err() == nil {
			log.Printf("stream error: %v; reconnecting in %ds", err, backoffSec)
			journal.Flush()
			stats.Flush()
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(backoffSec) * time.Second):
			}
			if backoffSec < 60 {
				backoffSec *= 2
			}
			continue
		}
		backoffSec = 1
	}
	log.Println("capture stopped")
}

func run(ctx context.Context, cfg config.Config, journal *store.Journal, stats *store.LineWriter) error {
	client, err := stream.Dial(ctx, cfg.StreamURL)
	if err != nil {
		return err
	}
	defer client.Close()

	providers := map[string][]string{}
	for _, m := range cfg.Markets {
		providers[m.Provider] = append(providers[m.Provider], m.Coin)
	}
	for provider, coins := range providers {
		if _, err := client.Subscribe("candles", stream.SubPayload{
			Symbols: coins, Providers: []string{provider}, Intervals: cfg.Intervals,
		}); err != nil {
			return err
		}
		if _, err := client.Subscribe("marketStats", stream.SubPayload{
			Symbols: coins, Providers: []string{provider},
		}); err != nil {
			return err
		}
		if _, err := client.Subscribe("trades", stream.SubPayload{
			Symbols: coins, Providers: []string{provider},
		}); err != nil {
			return err
		}
	}
	log.Printf("capturing %d markets, intervals %v -> %s", len(cfg.Markets), cfg.Intervals, cfg.DataDir)

	ofi := newOFIWriter(cfg.DataDir)
	defer ofi.Close()

	flush := time.NewTicker(30 * time.Second)
	defer flush.Stop()
	written := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-client.Errs():
			return err
		case <-flush.C:
			journal.Flush()
			stats.Flush()
			ofi.Flush()
			log.Printf("journaled %d candles", written)
		case ev, ok := <-client.Events():
			if !ok {
				return nil
			}
			switch {
			case ev.Candle != nil && ev.Candle.IsFinal:
				if err := journal.Append(ev.Candle.Core()); err != nil {
					return err
				}
				written++
			case ev.Trade != nil:
				if err := ofi.Observe(ev.Trade); err != nil {
					return err
				}
			case ev.Stats != nil:
				if err := stats.Append(ev.Stats); err != nil {
					return err
				}
			}
		}
	}
}

// OFIBar aggregates the trade tape to one signed-flow bar per market-minute —
// the coarsest granularity the OFI literature needs and a tiny fraction of the
// raw tape's volume.
type OFIBar struct {
	Time    int64   `json:"t"`
	BuyVol  float64 `json:"bv"`
	SellVol float64 `json:"sv"`
	BuyN    int     `json:"bn"`
	SellN   int     `json:"sn"`
	Last    float64 `json:"px"`
}

type ofiWriter struct {
	root    string
	bars    map[string]*OFIBar
	writers map[string]*store.LineWriter
}

func newOFIWriter(root string) *ofiWriter {
	return &ofiWriter{root: root, bars: map[string]*OFIBar{}, writers: map[string]*store.LineWriter{}}
}

func (w *ofiWriter) Observe(t *stream.Trade) error {
	key := t.Provider + "/" + t.Symbol
	minute := t.Time / 60_000 * 60_000
	bar, ok := w.bars[key]
	if ok && bar.Time != minute {
		if err := w.emit(t.Provider, t.Symbol, bar); err != nil {
			return err
		}
		ok = false
	}
	if !ok {
		bar = &OFIBar{Time: minute}
		w.bars[key] = bar
	}
	size := t.SizeF()
	if t.Side == "buy" {
		bar.BuyVol += size
		bar.BuyN++
	} else {
		bar.SellVol += size
		bar.SellN++
	}
	bar.Last = t.PriceF()
	return nil
}

func (w *ofiWriter) emit(provider, symbol string, bar *OFIBar) error {
	day := time.UnixMilli(bar.Time).UTC().Format("2006-01-02")
	path := filepath.Join(w.root, provider, symbol, "ofi1m", day+".ndjson.gz")
	lw, ok := w.writers[path]
	if !ok {
		for p, old := range w.writers {
			if filepath.Dir(p) == filepath.Dir(path) {
				old.Close()
				delete(w.writers, p)
			}
		}
		var err error
		lw, err = store.NewLineWriter(path)
		if err != nil {
			return err
		}
		w.writers[path] = lw
	}
	return lw.Append(bar)
}

func (w *ofiWriter) Flush() {
	for _, lw := range w.writers {
		lw.Flush()
	}
}

func (w *ofiWriter) Close() {
	for _, lw := range w.writers {
		lw.Close()
	}
}
