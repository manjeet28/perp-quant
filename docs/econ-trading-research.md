# Economics-based trading: evidence review

2026-09-14. Three agent sweeps (~100 sources) + in-house 25y validation.
Companion verdicts already coded: autobias rules gated per backtest
(internal/macro), gold daily rule refuted (16-cell lag/horizon grid: best
IC +0.053 < 1 SE under multiple testing — no predictive lag anywhere).

## The organizing principle the literature settled for us

**Macro transmission to liquid assets is contemporaneous (minutes);
the exploitable edge is DRIVER-SIDE PERSISTENCE.** Yield changes
autocorrelate ~1 month (Sihvonen RoF 2024, Sharpe >0.8 short maturities;
post-FOMC drift in yields: 10bp surprise → 1.7bp same day, ~14bp by t+50d).
So: compute bias from current driver state; profit because driver moves
continue — never because the dependent lags. Our USDJPY rule (IC 0.13,
2020+ hit 55.5%) sits at the honest-macro-IC ceiling (0.05–0.15) and is
externally corroborated (Molodtsova-Papell Taylor-rule OOS; AQR Monetary
Policy theme; LSEG rate-differential analyses).

## Validated building blocks (ranked for autobias)

1. **Rate-differential trend, generalized G10** — the USDJPY mechanism
   applied wider. Highest confidence addition.
2. **AQR Economic Trend / macro momentum** — ~1y trends in fundamentals
   themselves (growth, inflation, trade, policy, risk aversion); Sharpe
   0.7–1.0, corr 0.4 to price trend, +13.7% avg in worst S&P quarters.
   Weekly/monthly cadence; hardest data need = forecast revisions
   (GDPNow revision stream is the free substitute).
3. **Growth-surprise momentum** (Soebhag 2020): forecasters anchor →
   surprises autocorrelate; global growth-surprise index → +1.5%/mo
   top-bottom equity spread, negative for bonds. INFLATION surprises
   predict nothing. Equal-weighted index predicts nothing — recursive
   impact weights (Scotti) required or the alpha is fake.
4. **Curve carry/momentum** (FAJ 2019 Sharpe 0.68 US; global IR ~1) —
   parked: MFP lists no rates instruments; applies to the FX system later.
5. **Commodity basis/backwardation** (Gorton-Rouwenhorst) — weekly state
   input for the CL rule.
6. **Kilian sign filter** — oil↑+SPX↑ = demand shock (risk-on, bond-bear);
   oil↑+SPX↓ = supply shock (gold/CHF-bull). Contemporaneous classifier
   that flips transmission signs; the implementable residue of the
   oil-shock literature.

## Refuted / drop list (with reasons)

- Gold/silver daily macro-momentum: contemporaneous everywhere (in-house
  grid + Fed event studies: repricing in minutes). Gold-real-yield link
  ALSO structurally weakened since 2022 (CB buying ~1,000t/yr; corr −0.72
  → −0.4). Erb-Harvey: gold hedges inflation at no horizon.
- Curve inversion as daily/weekly bias (10–33 month lags).
- FX carry (post-GFC ~0), PPP value (5y horizon), quadrant/HMM regime
  frameworks (hindsight; walk-forward keeps a fraction).
- Unconditional announcement-day premia (Ernst-Gilbert-Hrdlicka: Sharpe
  similar on/off announcement days once corrected); pre-FOMC drift dead
  post-2015.

## Release-surprise module (phase 2) — PRE-REGISTERED spec

Full spec in the agent report; the binding facts:
- Speed: FX/rates fully priced by ~t+2min (post-8:32 moves independent of
  the jump; NY Fed: t+30min response ≈ close response). Index futures:
  the spike IS the move (MNQ falsification study). **Gold is the one
  documented slow adjuster** (>5min, asymmetric: misses > beats,
  dovish > hawkish) — grade C; FX D; indices F.
- 40% of the move happens BEFORE the release (leakage/pre-drift) — a
  post-print follower harvests the remainder only.
- Sign maps are regime-dependent (Boyd-Hu-Jagannathan good-news-is-bad-news;
  Sobti gold sign-flips under debasement regimes; Swanson-Williams betas
  die at ZLB) → rolling 36-print betas with sign-stability gate.
- Spec v1: US CPI (core m/m) + NFP composite (0.5 headline + 0.25 revision
  + 0.25 AHE, unemployment veto) + FOMC-vs-futures; |z| ≥ 1.0 threshold;
  consensus snapshotted evening prior (FF cross-checked vs Investing.com,
  >0.25σ disagreement = no-trade); entry t+3min limit-only with spread and
  direction-confirmation filters, no entry after t+15; hold 2h, hard exit
  4h; gold sized 1.25x on misses; Q1 CPI half-weight; benchmark-revision
  days excluded. SHIPS PAPER-FIRST with kill rules: per asset, 40 events,
  net expectancy > 0 at t > 1.5 or dropped; gold specifically needs
  > 2bps/trade net or the module is archived. Expected value honest:
  gold ≈ 0 to +4bps/trade net; FX ≈ 0; indices ≤ 0. The durable value is
  the surprise-measurement infrastructure (composite z, revisions, regime
  flag) — the harvestable continuation lives in ORDER FLOW (Evans-Lyons),
  which is v2.

## Conflict/uncertainty layer — de-risk only (phase 3)

- GPR (Caldara-Iacoviello): gold hedges THREATS not acts; oil sign depends
  on supply-relevance; free daily index is batch-published (backtest labels
  only, not a live trigger). EPU predicts HIGHER 3m equity returns (+1.5%/σ)
  — the naive de-risk sign is backwards. Equity conflict drawdowns recover
  < 39 days in 19/20 cases; the persistent regime is physical oil-supply
  disruption (months). BTC hedges nothing (−7–9% overnight on strikes).
- Verdict: enum classifier {NONE, THREAT, ACT, ACT_OIL_SUPPLY,
  DEESCALATION} × confidence × country; two-source corroboration; actions
  de-risk-only (ACT → halve gross 48–72h; ACT_OIL_SUPPLY Russia/Gulf/
  Hormuz → de-risked until supply status resolves; DEESCALATION → release
  fast). Judged on drawdown stats, not Sharpe. AP-hack case (2013, −$136B
  on one fake tweet) is why single-source never acts.
- Elections: uncertainty overpriced; the documented edge is re-risk on
  resolution, not de-risk into it.

## Sequencing

1. Now: generalize rate-diff rule (autobias), Kilian sign filter on CL.
2. Phase 2: release-surprise module, paper-first, pre-registered above.
3. Phase 3: conflict enum de-risk layer (shadow quarter).
4. FX system era: economic trend, growth-surprise momentum, curve carry.
