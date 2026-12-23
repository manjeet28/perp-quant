package tests

import (
	"testing"
	"time"

	"perpquant/internal/risk"
)

func builderLimits() risk.Limits {
	return risk.Limits{
		StartingBalance: 50_000,
		DailyLossPct:    2,
		MaxDrawdownPct:  4,
		TrailingMLL:     true,
		MLLLockAbove:    100,
		DailySoftPause:  true,
	}
}

func day(n int) time.Time {
	return time.Date(2026, 1, 5, 17, 0, 0, 0, time.UTC).AddDate(0, 0, n)
}

func TestBuilderFloorTrailsEndOfDayHighsOnly(t *testing.T) {
	e := risk.New(builderLimits())
	e.Update(day(0), 50_000)
	if got := e.MLLFloor(); got != 48_000 {
		t.Fatalf("initial floor = %.0f, want 48000", got)
	}

	e.Update(day(0).Add(time.Hour), 51_500)
	if got := e.MLLFloor(); got != 48_000 {
		t.Fatalf("intraday spike moved the floor to %.0f, want it pinned at 48000", got)
	}

	e.Update(day(0).Add(2*time.Hour), 50_800)
	e.Update(day(1), 50_800)
	if got := e.MLLFloor(); got != 48_800 {
		t.Fatalf("floor after a 50800 close = %.0f, want 48800", got)
	}
}

func TestBuilderFloorNeverRetreats(t *testing.T) {
	e := risk.New(builderLimits())
	e.Update(day(0), 50_000)
	e.Update(day(1), 51_000)
	e.Update(day(2), 51_000)
	if got := e.MLLFloor(); got != 49_000 {
		t.Fatalf("floor = %.0f, want 49000", got)
	}
	e.Update(day(2).Add(time.Hour), 50_200)
	e.Update(day(3), 50_200)
	if got := e.MLLFloor(); got != 49_000 {
		t.Fatalf("floor fell to %.0f after a losing day, want it held at 49000", got)
	}
}

func TestBuilderFloorLocksAtHundredAboveStart(t *testing.T) {
	e := risk.New(builderLimits())
	e.Update(day(0), 50_000)
	e.Update(day(1), 52_100)
	e.Update(day(2), 52_100)
	if got := e.MLLFloor(); got != 50_100 {
		t.Fatalf("floor at the pivot = %.0f, want 50100", got)
	}
	if !e.MLLLocked() {
		t.Fatal("floor should report locked once it reaches start+100")
	}

	e.Update(day(3), 56_000)
	e.Update(day(4), 56_000)
	if got := e.MLLFloor(); got != 50_100 {
		t.Fatalf("floor kept trailing to %.0f after the lock, want 50100", got)
	}
}

func TestBuilderDailyLimitPausesWithoutBreaching(t *testing.T) {
	e := risk.New(builderLimits())
	e.Update(day(0), 50_000)
	e.Update(day(0).Add(time.Hour), 49_000)

	if !e.DailyStopped() {
		t.Fatal("hitting the daily floor should stop the session")
	}
	if e.Breached() {
		t.Fatal("the daily loss limit is a soft pause and must not breach the account")
	}

	e.Update(day(1), 49_000)
	if e.DailyStopped() {
		t.Fatal("the pause should clear when the New York day rolls")
	}
}

func TestBuilderMLLBreachIsTerminal(t *testing.T) {
	e := risk.New(builderLimits())
	e.Update(day(0), 50_000)
	e.Update(day(0).Add(time.Hour), 47_999)
	if !e.Breached() {
		t.Fatal("equity below the trailing floor must breach")
	}
}

func TestStaticAccountsAreUnaffected(t *testing.T) {
	lim := builderLimits()
	lim.TrailingMLL, lim.DailySoftPause = false, false
	e := risk.New(lim)
	e.Update(day(0), 50_000)
	e.Update(day(1), 52_100)
	e.Update(day(2), 52_100)
	if got := e.MLLFloor(); got != 48_000 {
		t.Fatalf("static floor moved to %.0f, want it fixed at 48000", got)
	}
	e.Update(day(2).Add(time.Hour), 51_000)
	if !e.Breached() {
		t.Fatal("without the soft pause a daily-floor touch must still breach")
	}
}
