package tests

import (
	"testing"

	"perpquant/internal/core"
	"perpquant/internal/execsim"
)

func TestSlippageCryptoByOIAndNotional(t *testing.T) {
	cases := []struct {
		oi, notional, want float64
	}{
		{600e6, 50_000, 0.8},
		{600e6, 300_000, 1.2},
		{600e6, 600_000, 2.0},
		{200e6, 50_000, 1.2},
		{50e6, 50_000, 2.0},
		{15e6, 200_000, 6.0},
		{5e6, 600_000, 16.0},
		{0, 50_000, 6.0},
	}
	for _, c := range cases {
		got := execsim.SlippageBps(core.Crypto, c.notional, c.oi)
		if got != c.want {
			t.Errorf("crypto oi=%v notional=%v: got %v want %v", c.oi, c.notional, got, c.want)
		}
	}
}

func TestSlippageIndexAndForex(t *testing.T) {
	if got := execsim.SlippageBps(core.Index, 150_000, 0); got != 0.5 {
		t.Errorf("index 150k: got %v want 0.5", got)
	}
	if got := execsim.SlippageBps(core.Index, 2_000_000, 0); got != 1.0 {
		t.Errorf("index 2M: got %v want 1.0", got)
	}
	if got := execsim.SlippageBps(core.Forex, 50_000, 0); got != 0.05 {
		t.Errorf("forex 50k: got %v want 0.05", got)
	}
}

func TestFeeAndSwapRates(t *testing.T) {
	if execsim.FeeBps(core.Crypto) != 3.0 || execsim.FeeBps(core.Forex) != 0.25 || execsim.FeeBps(core.Index) != 0.5 {
		t.Error("fee bps mismatch with published schedule")
	}
	if execsim.SwapDailyBps(core.Crypto) != 3.0 || execsim.SwapDailyBps(core.Forex) != 0.5 || execsim.SwapDailyBps(core.Index) != 1.5 {
		t.Error("swap bps mismatch with published schedule")
	}
}

func TestSimRoundTripAccounting(t *testing.T) {
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{
		"binance|BTCUSDT": {Class: core.Crypto, OpenInterestUsd: 1e9},
	})
	fill, err := acct.Trade("binance|BTCUSDT", core.Buy, 0.1, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	wantPrice := 100_000 * (1 + 0.8/10_000)
	if !close(fill.Price, wantPrice) {
		t.Errorf("buy fill price %v want %v", fill.Price, wantPrice)
	}
	wantFee := 0.1 * wantPrice * 3.0 / 10_000
	if !close(fill.Fee, wantFee) {
		t.Errorf("fee %v want %v", fill.Fee, wantFee)
	}
	sellFill, err := acct.Trade("binance|BTCUSDT", core.Sell, 0.1, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	if sellFill.Realized >= 0 {
		t.Errorf("flat round trip at same mark must lose slippage: realized %v", sellFill.Realized)
	}
	size, _ := acct.PositionSize("binance|BTCUSDT")
	if size != 0 {
		t.Errorf("expected flat, got %v", size)
	}
	if acct.Balance >= 100_000 {
		t.Errorf("round trip must cost fees+slippage, balance %v", acct.Balance)
	}
}

func TestSimFlipCarriesNewEntry(t *testing.T) {
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{"m": {Class: core.Index}})
	if _, err := acct.Trade("m", core.Buy, 1, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := acct.Trade("m", core.Sell, 3, 110); err != nil {
		t.Fatal(err)
	}
	size, entry := acct.PositionSize("m")
	if size != -2 {
		t.Fatalf("size %v want -2", size)
	}
	if entry < 109 || entry > 111 {
		t.Errorf("flip entry %v not near 110", entry)
	}
}

func TestSwapChargedHourlyBothSides(t *testing.T) {
	acct := execsim.NewAccount(100_000, map[string]execsim.MarketSpec{"m": {Class: core.Crypto, OpenInterestUsd: 1e9}})
	if _, err := acct.Trade("m", core.Sell, 0.1, 100_000); err != nil {
		t.Fatal(err)
	}
	before := acct.Balance
	acct.ApplySwapHour(map[string]float64{"m": 100_000})
	charge := before - acct.Balance
	want := 0.1 * 100_000 * 3.0 / 10_000 / 24
	if !close(charge, want) {
		t.Errorf("hourly swap %v want %v", charge, want)
	}
}

func close(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 1e-6*(1+b)
}
