package execsim

import (
	"context"
	"math"

	"perpquant/internal/core"
)

// Adapter exposes Account through the engine.Executor shape.
type Adapter struct {
	Acct *Account
}

func (a *Adapter) Position(market string) (float64, float64) {
	return a.Acct.PositionSize(market)
}

func (a *Adapter) Equity(marks map[string]float64) float64 {
	return a.Acct.Equity(marks)
}

func (a *Adapter) Trade(_ context.Context, market string, side core.Side, size, mark float64) error {
	_, err := a.Acct.Trade(market, side, size, mark)
	return err
}

func (a *Adapter) Flatten(_ context.Context, market string, mark float64) error {
	size, _ := a.Acct.PositionSize(market)
	if size == 0 {
		return nil
	}
	side := core.Sell
	if size < 0 {
		side = core.Buy
	}
	_, err := a.Acct.Trade(market, side, math.Abs(size), mark)
	return err
}
