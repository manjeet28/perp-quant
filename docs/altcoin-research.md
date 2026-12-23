# Altcoin cross-section & weekday/weekend regime research

Compiled 2026-09-12. Three literature sweeps (cross-sectional factors, weekend/calendar
effects, scanner architectures) plus in-house tests on our own journals (6.7y Binance
hourly, 10-coin universe: BTC ETH SOL XRP BNB DOGE LINK UNI NEAR ZEC).

Venue universe reality check: 17 crypto markets on MyFundedPerps; only ~9 true alts.
NVDA/SPCX/MU/SNDK/WLFI are tokenized-equity/pre-IPO perps, CL is WTI. Slippage tier
worsens below ~$500M OI (NEAR, LINK, UNI, WLFI, MU territory).

---

## A. In-house empirical results (our data, net of 6bps/leg)

### A1. Weekday/weekend split is real and matches the hypothesis
- Daily top-3 momentum rotation (rank by trailing 28d return, hold 24h):
  **weekend days +0.45%/day (seg Sharpe 1.74) vs weekdays +0.29%/day (0.92)**.
- BTC buy-hold mirror image: weekend +0.07%/day (Sharpe 0.34) vs weekday +0.16% (0.77).
- Alts retain more vol on weekends (we/wd vol ratio 0.82–0.88) than BTC (0.74).
- Per-coin weekend drift (SOL +144%, ZEC +202% ann. in 2023+) has t of only 1–2 —
  the rotation result carries the weight, not raw drift.

### A2. Cross-sectional momentum works on OUR liquid universe
4wk lookback / 1wk hold, top3−bottom3 of 10, net of costs:
- Sharpe 1.18 (2020-22), 1.12 (2023-24), 0.89 (2025-now). Decaying but alive everywhere.
- **Long-only top-3: Sharpe 1.46 full sample AND 1.46 in 2023+ (+108%/yr).**
  Includes beta — fine for prop extraction under our stop stack.
- 1wk/1wk momentum also positive (0.82); 4wk+ holding decays.

### A3. Weekly reversal is decisively dead here
Long-losers/short-winners 1wk/1wk: **−89%/yr (Sharpe −1.15)**. Liquid alts continue,
they don't mean-revert weekly. Matches Zaremba 2021 (large caps show daily/weekly
MOMENTUM; reversal is a micro-cap artifact). Do not fade alt winners at short horizons.

---

## B. Cross-sectional factor literature (what survives post-2021)

### Alive
1. **Time-series trend per alt, vol-targeted, long-tilted** — strongest realistic-cost
   evidence. Han-Kang-Ryu (15bps costs, margin modeling): TSM strong where XSM is weak;
   short legs get killed by loser rebounds (+30% squeezes inside downtrends).
   Zarattini-Pagani-Barbon "Catching Crypto Trends" 2025: Donchian ensemble + vol
   sizing, long-only top-20 rotation, Sharpe >1.5, +10.8% ann alpha vs BTC, costs
   handled. The template for our alt book.
2. **Medium-horizon XS reversal** — sort 6–10wk (BTC-residual) return, hold 4–8wk.
   Kiefer-Nowotny 2026 (70 Binance tokens, 2021–2026, i.e. post-decay OOS):
   8–10wk reversal 39.6% ann, Sharpe 0.96; 1.37 in high-vol names, 1.69 ex-largest.
   Dobrynskaya: strongest cell = sort 1-2wk, hold 10-12wk; loser-rebound driven.
   Monthly turnover → nearly cost-immune. Anti-correlated with trend book.
3. **XS momentum 1–4wk as a TILT, not standalone** — LTW 2022 canonical (2.5–4.1%/wk
   t≈2–2.7, 2014–2018, NO costs); post-2021: insignificant full-sample (FMPM 2025,
   one −255% momentum crash), Starkiller OOS absolute returns negative but relative
   spread survived. Our A2 result likely stronger because universe is pre-filtered
   liquid ($100M+ OI) — Fieberg 2024: momentum survives in LARGE caps.
   Gate: switch off in top-quintile cross-sectional dispersion (Zhang-Makgolo 2026)
   and non-bull regimes; expect a fraction of published spreads.
4. **Funding as overlay/veto** — BIS WP1087: carry >10%/yr avg, but high carry
   PREDICTS crashes; cash-and-carry Sharpe 6.45 (2020-24) → negative 2025.
   SSRN 6701738: naive funding/OI/volume-z cross-sectional rankers = net Sharpe −2.91.
   Use funding percentile as crowding veto + PnL accounting, never as ranker.

### Dead / inapplicable to 9 liquid alts
- 1-day & intraday reversal (gross edge ~1.3bp vs our 6bp cost; sign flips in majors).
- Size/illiquidity premium (micro-cap artifact; no size dispersion in our names).
- Beta-to-BTC sorts (never significant), MAX/IVOL (sign unstable; IVOL is POSITIVE
  in crypto — opposite of equities).
- Google-trends attention (weekly, ambiguous tickers UNI/NEAR/LINK).
- Naive carry harvest (arbed away 2025).
- CME-gap weekend trade (CME went 24/7 May 2026 — structurally dead).

---

## C. Weekend/calendar literature

- **BTC has NO weekend return premium post-2020** (2014-2024 HAC-robust study); vol
  and volume just drop. Day-of-week return dummies are coin-specific and unstable.
- **Weekend = pure-crypto retail regime**: ~50% of BTC realized variance now in US
  hours (was 38% pre-2021, structural break Nov 2021); ETF flows stop on weekends;
  BTC weekend volume share down to ~13% (28.5% pro-rata). Weekdays are the
  macro-beta regime — FOMC/CPI hours nearly double BTC vol.
- **Weekend momentum conditioning**: one (weak-venue) 2025 paper: momentum ~2x on
  weekends, strongest in alts (41bp vs 19bp/day). Weak alone, but independently
  matches our A1 result. No credible institutional publication of the weekend alt
  rotation — uncrowded or unproven; our own forward test decides.
- **Weekend risk is the catch**: spreads more than double, volume −20–40%; average
  vol lower but LEFT TAIL FATTER per unit volume (Dec 2021 Sat −21% BTC; Feb 2026
  Sun ETH −17%; Oct 2025 $19B cascade: alts −30–90%, avg token DD 47%).
  → weekend alt book at REDUCED gross with wider stops, never upsized.
- **Equity perps on weekends: underlying closed** — price = sentiment vs stale
  oracle; holding NVDA/SPCX/MU/SNDK over a weekend is a Monday-gap bet. Avoid.
- **Vol model should carry a weekend dummy**: HAR + day-of-week dummies cuts OOS
  MSE ~30% (also Hansen/Kim/Kimbrough JFE 2024: periodicity growing stronger).
- Execution detail: quarter-hour volume/vol spikes (top-of-hour +32% volume in
  first 10s) — avoid firing orders exactly at :00.

---

## D. Scanner/universe design (CTA literature)

- **Breadth beats picking**: per-asset TSMOM Sharpe 0.15–0.3; portfolio Sharpe >1
  comes from breadth + vol scaling (MOP 2012, Baltas-Kosowski). Quantica: equal-risk
  SR 0.93 vs 0.54 concentrated. Man AHL crypto: optimum ~10–15 coins.
- **Never rank by raw |signal|**: forecast response is nonlinear (sigmoid/cubic —
  reversion at extremes). Top-1 selection picks the reverting tail. Cap forecasts
  ~2x average (Carver).
- **Carver speed limit** as the universe gate: round-trip cost × annual turnover
  < ~0.13 SR. At 6bps + our trend speed: BTC ETH SOL XRP BNB DOGE LINK pass;
  UNI NEAR ZEC HYPE conditional on OI tier; equity perps excluded; CL kept
  (only independent risk source).
- **Trend quality gate**: "Breaking Bad Trends" (FAJ 2024) — halve size when fast
  (≤3d) and slow (≥2–4wk) signals disagree; 4.3% vs 1.8%/yr last decade, 55 assets.
  Better evidenced than Kaufman ER/R².
- **Correlation control**: crypto PC1 ≈ 45% of variance; scale cluster gross by
  1/√(1+(n−1)ρ̄); max ~3 concurrent same-direction crypto positions; net BTC-beta
  cap ≈ one full BTC position. Alt dispersion FALLS in bears.
- **Universe switching by regime is NOT supported**; per-asset signal conditioning
  and static structural selection are. Weekend = risk-budget change, not universe swap.
- **Multiple testing**: 15 assets at ρ̄≈0.6 ≈ 4–6 effective tests. Validate ONE
  pooled signal family once, identical params on every asset, never per-asset tuning.
  Every new feature = a trial (t>3 / DSR>0.95 — our existing gate).
- Compression (ATR/BB percentile) predicts expansion NOT direction — overlay only.

---

## E. Synthesis → build plan

The defensible architecture (regime split by SIGNAL and RISK BUDGET, not universe swap):

1. **Weekday book (unchanged)**: BTC tsmb(168/25) speedrun config — weekdays are
   BTC's macro-drift regime and its best liquidity.
2. **Weekend alt sleeve**: long-only top-2/3 by trailing 28d return among the liquid
   alt set (SOL XRP BNB DOGE LINK + conditionally ZEC/HYPE), vol-targeted at
   REDUCED gross (~0.5–0.7x weekday vol target), wider stops, entered Friday-ish,
   exited/re-ranked Monday. In-house: weekend Sharpe 1.74. Replaces the current
   blunt weekend-mult 0.7 on BTC with a better-paid weekend exposure.
3. **Medium-horizon reversal sleeve (later, funded account)**: long bottom-3 alts by
   6–10wk BTC-residual return, hold 4–8wk. Best post-2021 OOS factor, cost-immune,
   anti-correlated with trend. Needs shorting discipline decisions; long-only first.
4. **Overlays everywhere**: forecast cap 2x, fast/slow-disagreement halving,
   funding-percentile veto, BTC-beta cluster cap, weekend dummy in EWMA vol,
   no equity perps over weekends, avoid :00 execution.
5. **Validation before deployment**: pooled evalsim-style episodic replay of the
   combined weekday-BTC + weekend-alt book; gate with existing PBO/DSR/null stack;
   each design variant counted as a trial.

Priority order: (2) weekend alt rotation → evalsim validation → sandbox forward,
then (3)+(4) on the funded account timeline.
