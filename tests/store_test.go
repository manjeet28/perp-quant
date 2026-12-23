package tests

import (
	"testing"

	"perpquant/internal/core"
	"perpquant/internal/store"
)

func TestJournalRoundTrip(t *testing.T) {
	dir := t.TempDir()
	j := store.NewJournal(dir)
	base := int64(1_757_500_000_000)
	for i := 0; i < 5; i++ {
		c := core.Candle{
			Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
			OpenTime: base + int64(i)*60_000, CloseTime: base + int64(i+1)*60_000,
			Open: 100, High: 101, Low: 99, Close: 100.5, Volume: 12.5, Final: true,
		}
		if err := j.Append(c); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}

	j2 := store.NewJournal(dir)
	dup := core.Candle{Provider: "binance", Symbol: "BTCUSDT", Interval: "1m",
		OpenTime: base, CloseTime: base + 60_000, Open: 100, High: 102, Low: 99, Close: 101, Volume: 13, Final: true}
	if err := j2.Append(dup); err != nil {
		t.Fatal(err)
	}
	if err := j2.Close(); err != nil {
		t.Fatal(err)
	}

	candles, err := store.ReadCandles(dir, "binance", "BTCUSDT", "1m")
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 5 {
		t.Fatalf("got %d candles want 5 after dedup", len(candles))
	}
	if candles[0].Close != 101 {
		t.Errorf("dedup must keep the later record, close %v", candles[0].Close)
	}
	for i := 1; i < len(candles); i++ {
		if candles[i].OpenTime <= candles[i-1].OpenTime {
			t.Fatal("candles not strictly ordered")
		}
	}
}
