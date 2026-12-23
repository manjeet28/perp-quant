package risk

import (
	"fmt"
	"time"
)

type Limits struct {
	StartingBalance     float64
	DailyLossPct        float64
	MaxDrawdownPct      float64
	BufferPct           float64
	MaxPositionNotional float64
	MLLLockedToStart    bool

	// Builder geometry: the MLL floor trails end-of-day equity highs until it
	// reaches StartingBalance+MLLLockAbove, then freezes there permanently.
	TrailingMLL    bool
	MLLLockAbove   float64
	DailySoftPause bool
}

// Envelope enforces the prop-account rules locally before any order is sent.
type Envelope struct {
	lim            Limits
	dayStartEquity float64
	equity         float64
	dayKey         string
	mllFloor       float64
}

func New(lim Limits) *Envelope {
	return &Envelope{lim: lim, mllFloor: lim.StartingBalance * (1 - lim.MaxDrawdownPct/100)}
}

var nyLoc = mustNY()

func mustNY() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}

func DayKey(t time.Time) string { return t.In(nyLoc).Format("2006-01-02") }

// Update records fresh equity, rolling the daily anchor at midnight New York.
func (e *Envelope) Update(t time.Time, equity float64) {
	key := DayKey(t)
	if key != e.dayKey {
		if e.dayKey != "" {
			e.ratchet(e.equity)
		}
		e.dayKey = key
		e.dayStartEquity = equity
	}
	e.equity = equity
}

// ratchet raises the trailing floor to the just-closed day's equity less the
// drawdown allowance, capped at the lock level. It never moves down.
func (e *Envelope) ratchet(eod float64) {
	if !e.lim.TrailingMLL {
		return
	}
	f := eod - e.lim.StartingBalance*e.lim.MaxDrawdownPct/100
	if lock := e.lim.StartingBalance + e.lim.MLLLockAbove; f > lock {
		f = lock
	}
	if f > e.mllFloor {
		e.mllFloor = f
	}
}

// MLLLocked reports that the trailing floor has frozen and time is no longer
// eroding the account.
func (e *Envelope) MLLLocked() bool {
	return e.lim.TrailingMLL && e.mllFloor >= e.lim.StartingBalance+e.lim.MLLLockAbove
}

func (e *Envelope) DailyFloor() float64 {
	return e.dayStartEquity - e.lim.StartingBalance*e.lim.DailyLossPct/100
}

func (e *Envelope) MLLFloor() float64 {
	if e.lim.MLLLockedToStart {
		return e.lim.StartingBalance
	}
	if e.lim.TrailingMLL {
		return e.mllFloor
	}
	return e.lim.StartingBalance * (1 - e.lim.MaxDrawdownPct/100)
}

func (e *Envelope) DailyRoom() float64 { return e.equity - e.DailyFloor() }
func (e *Envelope) MLLRoom() float64   { return e.equity - e.MLLFloor() }

// DayPnL is equity gained since the NY-midnight anchor.
func (e *Envelope) DayPnL() float64 { return e.equity - e.dayStartEquity }

// LockMLLToStart applies the platform's first-withdrawal rule: the MLL floor
// becomes exactly the starting balance, permanently.
func (e *Envelope) LockMLLToStart() { e.lim.MLLLockedToStart = true }

// Breached reports a hard rule breach: the account is already lost.
func (e *Envelope) Breached() bool {
	if e.equity < e.MLLFloor() {
		return true
	}
	if e.lim.DailySoftPause {
		return false
	}
	return e.equity <= e.DailyFloor()
}

// DailyStopped: today's remaining room is inside the buffer — flat until the NY day rolls.
func (e *Envelope) DailyStopped() bool {
	allowance := e.lim.StartingBalance * e.lim.DailyLossPct / 100
	return e.DailyRoom() <= allowance*e.lim.BufferPct/100
}

// MLLStopped: static-drawdown room is inside the buffer — flat permanently.
func (e *Envelope) MLLStopped() bool {
	allowance := e.lim.StartingBalance * e.lim.MaxDrawdownPct / 100
	return e.MLLRoom() <= allowance*e.lim.BufferPct/100
}

// HardStop reports that remaining room is inside either safety buffer.
func (e *Envelope) HardStop() bool {
	return e.DailyStopped() || e.MLLStopped()
}

// StopBudget is the equity loss from here that reaches the nearer buffered
// stop level — the dollar distance a server-side stop-loss must protect.
func (e *Envelope) StopBudget() float64 {
	dailyAllowance := e.lim.StartingBalance * e.lim.DailyLossPct / 100
	mllAllowance := e.lim.StartingBalance * e.lim.MaxDrawdownPct / 100
	buffer := e.lim.BufferPct / 100
	daily := e.DailyRoom() - dailyAllowance*buffer
	mll := e.MLLRoom() - mllAllowance*buffer
	budget := daily
	if mll < budget {
		budget = mll
	}
	if budget < 0 {
		return 0
	}
	return budget
}

func (e *Envelope) Day() string { return e.dayKey }

// CanIncrease gates opening or adding exposure.
func (e *Envelope) CanIncrease(currentNotional, addNotional float64) (bool, string) {
	if e.dayKey == "" {
		return false, "no equity observation yet"
	}
	if e.Breached() {
		return false, "rule breached"
	}
	if e.HardStop() {
		return false, fmt.Sprintf("inside safety buffer: daily room %.2f, mll room %.2f", e.DailyRoom(), e.MLLRoom())
	}
	if currentNotional+addNotional > e.lim.MaxPositionNotional {
		return false, fmt.Sprintf("notional cap: %.2f + %.2f > %.2f", currentNotional, addNotional, e.lim.MaxPositionNotional)
	}
	return true, ""
}

func (e *Envelope) Equity() float64          { return e.equity }
func (e *Envelope) DayStartEquity() float64  { return e.dayStartEquity }
func (e *Envelope) StartingBalance() float64 { return e.lim.StartingBalance }
