package tests

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"perpquant/internal/calendar"
	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
)

func writeCalendar(t *testing.T, path string, events []calendar.Event) {
	t.Helper()
	b, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCalendarWindowsAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cal.json")
	cpi := time.Date(2026, 9, 15, 12, 30, 0, 0, time.UTC)
	writeCalendar(t, path, []calendar.Event{{Title: "CPI y/y", Currency: "USD", Impact: "High", Time: cpi.UnixMilli()}})

	w, err := calendar.NewFile(path, 30*time.Minute, 60*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at   time.Time
		want bool
	}{
		{cpi.Add(-31 * time.Minute), false},
		{cpi.Add(-30 * time.Minute), true},
		{cpi, true},
		{cpi.Add(60 * time.Minute), true},
		{cpi.Add(61 * time.Minute), false},
	} {
		got, _ := w.Active(tc.at)
		if got != tc.want {
			t.Fatalf("Active(%s) = %v, want %v", tc.at, got, tc.want)
		}
	}
	if !w.Stale(cpi.Add(2 * time.Hour)) {
		t.Fatal("calendar past its last event should be stale")
	}

	// a refresh rewriting the file must be picked up without a restart
	fomc := cpi.Add(48 * time.Hour)
	writeCalendar(t, path, []calendar.Event{{Title: "FOMC Statement", Currency: "USD", Impact: "High", Time: fomc.UnixMilli()}})
	now := time.Now().Add(time.Hour)
	_ = os.Chtimes(path, now, now)
	if got, label := w.Active(fomc); !got || label != "FOMC Statement" {
		t.Fatalf("reloaded calendar: Active(fomc) = %v %q", got, label)
	}
}

// Inside a macro window the engine must flatten on the candle path and
// refuse re-entry until the window closes.
func TestEngineMacroWindowFlattens(t *testing.T) {
	market := "binance|BTCUSDT"
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		market: {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	exec := &execsim.Adapter{Acct: acct}
	env := risk.New(risk.Limits{
		StartingBalance: 100_000, DailyLossPct: 4, MaxDrawdownPct: 6,
		BufferPct: 25, MaxPositionNotional: 300_000,
	})
	base := int64(1_757_500_000_000)
	winStart := base + 20*60_000
	winEnd := base + 30*60_000
	window := func(tm time.Time) (bool, string) {
		ms := tm.UnixMilli()
		return ms >= winStart && ms <= winEnd, "CPI"
	}
	eng := engine.New(engine.Config{
		RebalanceFrac: 0.10, MinOrderNotional: 100, RiskWindow: window,
	}, []engine.MarketConfig{{ID: market, MaxNotional: 50_000, Ensemble: &signal.Ensemble{
		Members: []signal.Weighted{{Signal: signal.NewMomentum(5, 15), Weight: 1}},
	}}}, env, exec)
	eng.Log = log.New(io.Discard, "", 0)
	ctx := context.Background()

	price := 100_000.0
	sawPosition := false
	for i := 0; i < 40; i++ {
		price += 200
		if err := eng.OnCandle(ctx, syntheticCandleAt(i, price)); err != nil {
			t.Fatal(err)
		}
		size, _ := acct.PositionSize(market)
		closeTime := base + int64(i+1)*60_000
		inWindow := closeTime >= winStart && closeTime <= winEnd
		if inWindow && size != 0 {
			t.Fatalf("bar %d inside macro window still holds %v", i, size)
		}
		if size != 0 {
			sawPosition = true
		}
	}
	if !sawPosition {
		t.Fatal("expected a position outside the window")
	}
	if size, _ := acct.PositionSize(market); size == 0 {
		t.Fatal("expected re-entry after the window closed")
	}
}
