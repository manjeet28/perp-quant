package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"perpquant/internal/bias"
)

func TestBiasStoreScoreAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bias.json")
	write := func(dir float64, weight float64, exp time.Time) {
		b, _ := json.Marshal([]bias.Entry{{Market: "hyperliquid|xyz:GOLD", Dir: dir, Weight: weight, Expires: exp}})
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	future := time.Now().Add(48 * time.Hour)
	write(-1, 0.5, future)
	s, err := bias.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Score("hyperliquid|xyz:GOLD", time.Now()); got != -0.5 {
		t.Fatalf("score = %v, want -0.5", got)
	}
	if got := s.Score("hyperliquid|xyz:GOLD", future.Add(time.Hour)); got != 0 {
		t.Fatalf("expired score = %v, want 0", got)
	}
	if s.Score("binance|BTCUSDT", time.Now()) != 0 {
		t.Fatal("undeclared market must score 0")
	}

	v0 := s.Version()
	write(1, 1, future)
	now := time.Now().Add(2 * time.Hour)
	_ = os.Chtimes(path, now, now)
	if got := s.Score("hyperliquid|xyz:GOLD", time.Now()); got != 1 {
		t.Fatalf("reloaded score = %v, want +1", got)
	}
	if s.Version() == v0 {
		t.Fatal("version must bump on reload")
	}

	sig := &bias.Signal{S: s, Market: "hyperliquid|xyz:GOLD"}
	if !sig.Ready() || sig.Score() != 1 {
		t.Fatalf("signal adapter: ready %v score %v", sig.Ready(), sig.Score())
	}
}
