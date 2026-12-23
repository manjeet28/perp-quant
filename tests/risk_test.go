package tests

import (
	"testing"
	"time"

	"perpquant/internal/risk"
)

func limits() risk.Limits {
	return risk.Limits{
		StartingBalance:     100_000,
		DailyLossPct:        3,
		MaxDrawdownPct:      5,
		BufferPct:           25,
		MaxPositionNotional: 20_000,
	}
}

func TestFloorsFromStartingBalance(t *testing.T) {
	env := risk.New(limits())
	now := time.Date(2026, 9, 10, 15, 0, 0, 0, time.UTC)
	env.Update(now, 100_000)
	if env.DailyFloor() != 97_000 {
		t.Errorf("daily floor %v want 97000", env.DailyFloor())
	}
	if env.MLLFloor() != 95_000 {
		t.Errorf("mll floor %v want 95000", env.MLLFloor())
	}
}

func TestDailyAnchorRollsAtNYMidnight(t *testing.T) {
	env := risk.New(limits())
	ny, _ := time.LoadLocation("America/New_York")
	day1 := time.Date(2026, 9, 10, 23, 50, 0, 0, ny)
	env.Update(day1, 104_000)
	if env.DailyFloor() != 101_000 {
		t.Fatalf("day1 floor %v", env.DailyFloor())
	}
	day2 := time.Date(2026, 9, 11, 0, 5, 0, 0, ny)
	env.Update(day2, 103_000)
	if env.DailyFloor() != 100_000 {
		t.Errorf("day2 floor %v want 100000 (anchored to new day equity)", env.DailyFloor())
	}
}

func TestBufferBlocksBeforeBreach(t *testing.T) {
	env := risk.New(limits())
	now := time.Now()
	env.Update(now, 100_000)
	if ok, _ := env.CanIncrease(0, 10_000); !ok {
		t.Fatal("fresh account should allow opening")
	}
	env.Update(now, 97_800)
	if env.Breached() || env.HardStop() {
		t.Fatal("97800 leaves 800 daily room, above the 750 buffer")
	}
	env.Update(now, 97_700)
	if !env.HardStop() {
		t.Error("97700 leaves 700 daily room, inside the 750 buffer")
	}
	env.Update(now, 96_500)
	if !env.Breached() {
		t.Error("96500 breaches daily floor 97000")
	}
}

func TestNotionalCap(t *testing.T) {
	env := risk.New(limits())
	env.Update(time.Now(), 100_000)
	if ok, _ := env.CanIncrease(15_000, 6_000); ok {
		t.Error("21k notional must exceed 20k cap")
	}
	if ok, _ := env.CanIncrease(15_000, 4_000); !ok {
		t.Error("19k notional within cap should pass")
	}
}

func TestMLLLock(t *testing.T) {
	lim := limits()
	lim.MLLLockedToStart = true
	env := risk.New(lim)
	env.Update(time.Now(), 100_500)
	if env.MLLFloor() != 100_000 {
		t.Errorf("locked mll floor %v want 100000", env.MLLFloor())
	}
}
