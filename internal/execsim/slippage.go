package execsim

import "perpquant/internal/core"

// SlippageBps returns the platform's published market-order slippage tier.
func SlippageBps(class core.AssetClass, notional, openInterestUsd float64) float64 {
	switch class {
	case core.Index:
		switch {
		case notional <= 100_000:
			return 0.25
		case notional <= 200_000:
			return 0.5
		case notional <= 1_000_000:
			return 0.75
		default:
			return 1.0
		}
	case core.Forex:
		switch {
		case notional <= 100_000:
			return 0.05
		case notional <= 200_000:
			return 0.08
		case notional <= 1_000_000:
			return 0.12
		default:
			return 0.15
		}
	default:
		row := oiRow(openInterestUsd)
		switch {
		case notional <= 100_000:
			return row[0]
		case notional <= 500_000:
			return row[1]
		default:
			return row[2]
		}
	}
}

func oiRow(oi float64) [3]float64 {
	switch {
	case oi > 500_000_000:
		return [3]float64{0.8, 1.2, 2.0}
	case oi >= 100_000_000:
		return [3]float64{1.2, 1.8, 3.0}
	case oi >= 25_000_000:
		return [3]float64{2.0, 3.0, 5.0}
	case oi >= 10_000_000:
		return [3]float64{3.5, 6.0, 9.0}
	default:
		return [3]float64{6.0, 10.0, 16.0}
	}
}

// FeeBps is the per-fill commission by asset class (maker == taker).
func FeeBps(class core.AssetClass) float64 {
	switch class {
	case core.Forex:
		return 0.25
	case core.Index:
		return 0.5
	default:
		return 3.0
	}
}

// SwapDailyBps is the daily holding cost charged hourly on notional, both sides.
func SwapDailyBps(class core.AssetClass) float64 {
	switch class {
	case core.Forex:
		return 0.5
	case core.Index:
		return 1.5
	default:
		return 3.0
	}
}
