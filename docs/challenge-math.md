# Challenge First-Passage Math

The evaluation is a first-passage problem: cumulative P&L must reach the
target (+9–12% of starting balance, realized) before equity touches either
absorbing barrier — the static max-drawdown floor, or a single-day loss of 3%.
The daily limit resets at midnight New York, so it is a *nested* barrier: our
engine flattens at the buffered stop level (daily allowance × (1 − buffer))
and waits for the next day, converting the daily barrier into a truncation of
the daily return distribution rather than instant death. Gap-through-stop is
modeled as an overshoot on the stop level.

`internal/challenge` simulates this directly (intraday steps, Student-t(4)
innovations, stop-at-touch so a stopped day never recovers). Once a stopped
day cannot participate in its own recovery, the pass-probability curve in the
daily vol target is single-peaked — confirming the practitioner folklore and
giving us the peak's location. `cmd/challenge` sweeps it.

## Results (20k paths, buffer 25%, overshoot 20%, t-dof 4, 365d horizon)

Optimal daily vol target and pass probability by net annualized Sharpe:

| Net Sharpe | Select 9/3     | Prime 12/5     | Signature 10/6 |
| ---------- | -------------- | -------------- | -------------- |
| 0.0        | 3.00% → 28.9%  | 3.00% → 30.6%  | 3.00% → 38.2%  |
| 0.5        | 0.50% → 36.2%  | 0.75% → 40.9%  | 0.75% → 49.8%  |
| 1.0        | 0.50% → 50.3%  | 0.75% → 54.8%  | 0.75% → 62.9%  |
| 2.0        | 0.50% → 73.9%  | 0.50% → 80.3%  | 0.50% → 86.5%  |

Sanity check: at Sharpe 0 the Signature result matches the theoretical
zero-drift double-barrier probability B/(A+B) = 6/16 = 37.5%.

## What this decides

1. **Buy Signature.** 10/6 geometry dominates Select and Prime at every edge
   level — the wider static floor is worth more than the lower target.
2. **Vol target 0.5–0.75%/day** of starting balance for any plausible edge
   (Sharpe 0.5–2). More edge means *less* risk, not more: with Sharpe 2 the
   optimum drops to 0.5%/day because grinding is near-certain.
3. **Median pass takes 100–180 days** at these settings. Impatience (higher
   vol) buys speed at a direct cost in pass probability — e.g. Signature at
   Sharpe 1: 0.75% vol passes in a median 103 days at 62.9%, while 2% vol
   passes in 19 days at 47.1%. There is no time limit; only the 30-day
   inactivity rule forces any trade at all.
4. **With no edge the optimal play is maximum vol** (a fast coin flip) — the
   quantitative form of "why signal research must precede the challenge fee."
5. The live counterpart of the vol target is `sizing.Controller`: notional =
   VolBudgetFrac × cushion / forecast daily vol, capped by CushionMult ×
   cushion (Grossman-Zhou / Hsieh-Barmish), where cushion = min(daily room,
   MLL room). The vol forecast comes from HAR-RV (`internal/vol`) fitted on
   journaled intraday candles, EWMA online in backtests.

Re-run with the deployed strategy's measured net Sharpe and skew before
buying each account; `cmd/challenge -sharpe <x>` is the whole interface.
