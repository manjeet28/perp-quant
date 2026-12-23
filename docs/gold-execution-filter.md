# Gold execution filter

`pine/gold-execution-filter.pine`. Direction from an oil+yields+dollar
composite, entries gated by two validated execution rules. It is **not an alpha
signal** — it filters a direction, and every gate below earns its place from a
test on real CME data.

## Data

`cme/GC` and `cme/MGC` 1h back to 2024-05 (13.7k bars), 15m/5m for ~70 days,
plus `ref/DXYi`, `ref/US10Yi`, `ref/WTIi`, `ref/US05Yi` at 1h. Imported with:

    ./bin/importref -symbols GC=F -yinterval 60m -range 730d -as "cme|GC"

Kept separate from `hyperliquid/xyz:GOLD`, which is a synthetic perp. The
earlier VWAP work ran on that synthetic and was re-run here on real exchange
volume.

## What was rejected first

Across 43 strategy/hold combinations on 25 years of daily gold (SMA crosses,
MACD, Donchian, RSI both ways, Bollinger, TSMOM, ATR channels), the best was
TSMOM-120 at t=2.33. White's Reality Check: signal-free shuffles produced a
best-|t| of 2.47 at the median. **Data-snooping p = 0.57.** On 4H, p = 0.91.
No standard indicator survives on gold.

Also rejected: a gold session effect (demeaned 01-09 UTC t=0.45, split-half
+0.63/+0.13), VWAP mean reversion (fading >0.5 ATR from VWAP is t = -2.01,
price *continues*), and waiting for a VWAP reclaim before entering (-7.4 bp
versus -2.4 bp for entering at any close).

## Gate 1 — with-move side of session VWAP

Long only above VWAP in an uptrend; short only below it in a downtrend.

| regime | with | against | difference | t |
|---|---|---|---|---|
| downtrend / short | +0.48 bp | -7.39 bp | **+7.88 bp** | +3.40 |
| uptrend / long | +7.19 bp | -1.09 bp | **+8.28 bp** | +4.25 |

Near-identical magnitudes in both directions, which is what rules out the
80% bull-market drift: drift moves with and against equally inside a regime.
MAE is lower on the with-move side in both (57.3 vs 61.3, 58.1 vs 61.9).

Null requiring **both** regimes to clear: 0 of 150 shuffles reached the weaker
t of +3.40. **p < 0.007.**

## Gate 2 — no entry while the adverse move extends

| regime | during the impulse | after it stalls | MAE cut |
|---|---|---|---|
| downtrend / short a bounce | -11.07 bp | -3.91 bp | 10.0 bp |
| uptrend / long a dip | -10.39 bp | -0.43 bp | 12.3 bp |

Both stay negative, so this is a **risk rule, not an edge** — fading
counter-trend impulses loses in either direction even with perfect patience,
and the paired "gain from waiting" does not survive a null (it is mechanical:
entering before a local extreme is worse than after one in random data too).
It is in the script because it cuts MAE ~25%, and heat is the binding
constraint on a small account.

## Direction — the macro composite

    macro = -z(DXY) - z(US10Y) + 0.5 * z(WTI)

z is the 24-bar change standardised over 500 bars. As a **predictor** it is
nothing (sign of composite, t = 0.62). As the **direction input** to gate 1 it
beats price momentum:

| direction source | with-move | t |
|---|---|---|
| price 24h momentum | +4.58 bp | +4.84 |
| macro composite sign | +5.81 bp | +5.38 |
| both agree | +6.56 bp | +5.22 |

Split by regime the filter effect is lopsided — LONG +3.71 bp (t=1.72),
SHORT +11.39 bp (t=5.04) — and the null gives **p = 0.020**: it survives at
5% but not 1%, weaker than the price-momentum version. Default is
`macro + price agree`: fewer signals, best net per signal.

Per MGC at ~4300 after the $2.82 round turn: macro-long + with-move ≈ **+$28.70
a trade**, both-agree ≈ +$25.40, price-only ≈ +$16.90.

## The entry marker — why it is a zone, not a signal

The first version marked the first bar of each permitted run with a triangle.
Tested, that bar is the worst one in the zone:

| bar type | n | return | t | net $/MGC |
|---|---|---|---|---|
| all permitted bars | 4809 | +6.61 bp | 5.16 | +$25.61 |
| **first bar of a run** | 1229 | +0.77 bp | **0.32** | **+$0.51** |
| later bars in the run | 3580 | +8.62 bp | 5.72 | +$34.23 |

Mechanical: the first bar of a run is where price *just* crossed to the
with-move side, so displacement from VWAP is ~0 — the weakest possible version
of the validated condition. Requiring displacement fixes it:

| min displacement | n | per day | return | t | net $/MGC |
|---|---|---|---|---|---|
| 0.0 ATR | 4809 | 7.8 | +6.61 bp | 5.16 | +$25.61 |
| **0.5 ATR (default)** | 3017 | 4.9 | +9.64 bp | **5.85** | **+$38.61** |
| 0.75 ATR | 2316 | 3.8 | +10.32 bp | 5.61 | +$41.56 |
| 1.0 ATR | 1720 | 2.8 | +11.30 bp | 5.23 | +$45.78 |

t peaks at 0.5 ATR. The script shades the qualifying region rather than
marking a bar, because the edge is a property of the *state*, not of any
moment within it. Any bar in the green zone is an equally valid entry.

## Caveats

`TVC:US10Y` is a cash series and goes stale outside US hours; the yield leg is
frozen overnight and the test embeds that. The 500-bar z-score needs ~3 weeks
of 60m history to warm up. Results are one instrument, 2024-2026, and only the
long side was profitable in absolute terms. This belongs in the shadow book
before it carries live size.
