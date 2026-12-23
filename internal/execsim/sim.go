package execsim

import (
	"fmt"
	"math"

	"perpquant/internal/core"
)

type MarketSpec struct {
	Class           core.AssetClass
	OpenInterestUsd float64
}

type Position struct {
	Size  float64
	Entry float64
}

type Fill struct {
	Market   string
	Side     core.Side
	Size     float64
	Price    float64
	Notional float64
	Fee      float64
	Realized float64
}

// Account simulates balances and fills under the platform's published execution model.
type Account struct {
	Balance   float64
	Specs     map[string]MarketSpec
	Positions map[string]*Position
	Fills     []Fill
	FeesPaid  float64
	SwapPaid  float64
}

func NewAccount(balance float64, specs map[string]MarketSpec) *Account {
	return &Account{Balance: balance, Specs: specs, Positions: map[string]*Position{}}
}

func (a *Account) spec(market string) MarketSpec {
	if s, ok := a.Specs[market]; ok {
		return s
	}
	return MarketSpec{Class: core.Crypto}
}

func (a *Account) Trade(market string, side core.Side, size, mark float64) (Fill, error) {
	if size <= 0 || mark <= 0 {
		return Fill{}, fmt.Errorf("execsim: invalid trade size=%v mark=%v", size, mark)
	}
	s := a.spec(market)
	notional := size * mark
	slip := SlippageBps(s.Class, notional, s.OpenInterestUsd) / 10_000
	price := mark * (1 + slip)
	if side == core.Sell {
		price = mark * (1 - slip)
	}
	fee := size * price * FeeBps(s.Class) / 10_000
	pos, ok := a.Positions[market]
	if !ok {
		pos = &Position{}
		a.Positions[market] = pos
	}
	signed := size
	if side == core.Sell {
		signed = -size
	}
	realized := 0.0
	if pos.Size != 0 && sameSign(pos.Size, signed) {
		pos.Entry = (pos.Entry*math.Abs(pos.Size) + price*size) / (math.Abs(pos.Size) + size)
		pos.Size += signed
	} else if pos.Size != 0 {
		closing := math.Min(size, math.Abs(pos.Size))
		if pos.Size > 0 {
			realized = closing * (price - pos.Entry)
		} else {
			realized = closing * (pos.Entry - price)
		}
		pos.Size += signed
		if math.Abs(pos.Size) < 1e-12 {
			pos.Size = 0
			pos.Entry = 0
		} else if size > closing {
			pos.Entry = price
		}
	} else {
		pos.Size = signed
		pos.Entry = price
	}
	a.Balance += realized - fee
	a.FeesPaid += fee
	f := Fill{Market: market, Side: side, Size: size, Price: price, Notional: notional, Fee: fee, Realized: realized}
	a.Fills = append(a.Fills, f)
	return f, nil
}

// ApplySwapHour charges one hourly swap increment on every open position.
func (a *Account) ApplySwapHour(marks map[string]float64) {
	for market, pos := range a.Positions {
		if pos.Size == 0 {
			continue
		}
		mark, ok := marks[market]
		if !ok || mark <= 0 {
			mark = pos.Entry
		}
		s := a.spec(market)
		charge := math.Abs(pos.Size) * mark * SwapDailyBps(s.Class) / 10_000 / 24
		a.Balance -= charge
		a.SwapPaid += charge
	}
}

func (a *Account) Unrealized(marks map[string]float64) float64 {
	total := 0.0
	for market, pos := range a.Positions {
		if pos.Size == 0 {
			continue
		}
		mark, ok := marks[market]
		if !ok {
			continue
		}
		if pos.Size > 0 {
			total += pos.Size * (mark - pos.Entry)
		} else {
			total += -pos.Size * (pos.Entry - mark)
		}
	}
	return total
}

func (a *Account) Equity(marks map[string]float64) float64 {
	return a.Balance + a.Unrealized(marks)
}

func (a *Account) PositionSize(market string) (float64, float64) {
	if pos, ok := a.Positions[market]; ok {
		return pos.Size, pos.Entry
	}
	return 0, 0
}

func sameSign(a, b float64) bool { return (a > 0 && b > 0) || (a < 0 && b < 0) }
