# MyFundedFutures Builder 50K — account geometry

Rules as published (Sept 2026): target $3,000, MLL $2,000 trailing end-of-day
highs and locking permanently at $50,100, daily loss limit $1,000 as a **soft
pause** (session ends, account survives), 1 minimum day, no eval consistency
rule, 4 minis / 40 micros, auto-flatten 16:10 ET. Sim-funded: buffer $2,100,
$500 minimum payout, $2,000 maximum per cycle, 2 qualifying days, 50% payout
consistency, 5 payouts to the live account. Algo trading permitted since
July 2025.

Geometry is enforced by `risk.Envelope` (`TrailingMLL`, `MLLLockAbove`,
`DailySoftPause`), the same type the live loop consults. `cmd/buildersim`
drives it as a Monte Carlo.

## Calibration

With a static MLL, no costs and no daily limit, the sim returns **39.9%**
against the closed-form gambler's-ruin value `MLL/(MLL+target) = 40.0%`.

    ./bin/buildersim -static-mll -hard-dll -win 0.4 -rr 1.5 -cost 0 \
        -dll 1e9 -risk 100 -max-days 4000 -null=false

## The lock pivot

A session must **close at $52,100** before the floor freezes at $50,100. Until
then the drawdown is a ratchet that follows every end-of-day high. Past it the
floor is fixed and only $900 remains to target, so the risk is almost entirely
front-loaded: at $300 flat, **89% of all failures happen before the lock**.

## Sizing (50% win at 1.5:1, $8/round turn)

| risk before lock | after lock | pass | median days | zero edge |
|---|---|---|---|---|
| $100 | $400 | 86.1% | 20 | 4.4% |
| $200 | $400 | 82.8% | 8 | 18.9% |
| $300 | $300 | 77.6% | 5 | 25.0% |
| $750 | $300 | 66.3% | 2 | 36.7% |

The optimum flips on whether an edge exists. With one, tiptoe through the
ratchet and size up after the lock. Without one, the ratchet kills slow
traders and bold play is the only thing that reaches 36% — still a coin flip.
Five points of win rate is worth ~35 points of pass probability at $200/$400;
sizing across its whole range is worth ~15. **Edge dominates sizing here.**

## What each rule is worth

Pass rate at risk $200/$400, 50% win at 1.5:1:

| | hard DLL | soft pause |
|---|---|---|
| **static MLL** | 70.9% | 94.5% |
| **trailing MLL** | 59.8% | **82.8%** |

The trailing drawdown costs ~11 points; the soft pause is worth ~23. Builder's
geometry is net *favourable* against a hard-daily-limit account — the opposite
of the MFP Select account, where the daily floor was terminal.

## Payout policy

Sim-funded, 50% win at 1.5:1, risk $200/$400:

| withdraw/cycle | reach live | cash to trader |
|---|---|---|
| $500 | 64.2% | $1,402 |
| $1,000 | 59.5% | $2,696 |
| $2,000 | 59.9% | $5,282 |

Withdrawal size barely trades off against reaching the live account, because
the buffer resets to $2,100 against a floor frozen at $100 — $2,000 of room
every cycle regardless. **Withdraw the maximum.** Spread it over 3 sessions to
stay inside the 50% payout consistency rule.

## Caveat

All of the above is parametric. The win rate and R:R are assumptions, not
measurements. `-bootstrap` samples realised R-multiples from a file instead;
until that is fed real intraday results, these are conditional statements.
