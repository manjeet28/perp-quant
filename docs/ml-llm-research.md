# ML/LLM research for automated perp systems

Compiled 2026-09-13. Three sweeps: institutional/HFT disclosures, applied ML for
crypto perps (post-2022, cost-aware), LLMs in quant trading. ~90 sources reviewed,
graded skeptically. Full citation lists in the section notes; this doc keeps the
decision-relevant core.

---

## A. What institutions actually disclose (Man AHL, Two Sigma, Jane Street, HRT, XTX, Wintermute)

1. **Risk overlay sits ABOVE the model, always.** No firm lets an ML signal size
   positions without an independent vol-target/drawdown governor. AHL goes
   "risk-lean" when a captured effect decays. Oct 2025 cascade: even Wintermute's
   book broke — MMs shorting perps as hedges got liquidated and ADL force-closed
   "hedged" shorts. ADL risk is perp-specific and un-hedgeable at the margin.
2. **Simple beats complex until data volume proves otherwise.** HRT deploys the
   linear model over the random forest on principle; AHL caged its ML inside
   momentum-like behavior; Two Sigma's regime model is a plain GMM; Jane Street
   ran "brutally simple" linear regression for a decade before deep nets.
   Trees remain SOTA on tabular financial features (Grinsztajn NeurIPS 2022).
3. **Markets are anti-inductive** (Jane Street): competition squeezes signal out;
   ~1 useful unit per 100 units of data; a distribution-breaking crisis ~every
   year. Non-stationarity is the disease: changepoint detection bolted onto
   trend forecasting was worth +33% Sharpe (Oxford-Man "Slow Momentum with Fast
   Reversion") — more than any architecture upgrade.
4. **Execution ML before alpha ML.** AHL's most-praised ML system is a Thompson-
   sampling order router (maker/taker/route selection by realized slippage) —
   "as much impact as any trading system." Directly copyable at small scale.
5. **Evaluation noise swamps model deltas.** Quantopian's 888 live algos:
   backtest Sharpe predicts live with R² < 0.025, and more backtests = bigger
   live shortfall. AHL kills >90% of ideas before test trading.
6. **Man crypto specifics:** vol-scaled BTC left tails are more benign than the
   S&P's; costs cap the viable crypto trend universe at ~10-15 coins; TradFi
   trend transfers only with adjustment. (Matches our universe/cost gates.)
7. **LLM consensus across firms:** research productivity + text→feature
   conversion. "No LLM makes trading decisions" (Man). Nobody credible claims
   LLM-as-alpha-model.

## B. Applied ML for crypto perps — what survives costs

**Meta-finding (3+ independent sources): gross ML signal exists at 1h, naive
sign-following destroys it; the net edge comes from turnover discipline** —
trade only when predicted edge > ~2× cost. Hourly-BTC walk-forward study
(2018-2026): naive execution −50 to −92%/yr net for ALL model classes; with the
cost filter, long-only XGBoost 65%/yr, Sharpe 1.09 (though not statistically
distinguishable from buy-and-hold).

Ranked survivors for our stack:
1. **Meta-labeling** (López de Prado / JFDS series, open code): ML as a binary
   FILTER on our existing tsm signal — "will this trade net >6bps?" — never
   picking direction. Features we already have: signal t-stat, vol ratios,
   funding level/change, ΔOI, OFI z-scores, flow-variance compression,
   hour/day, cross-coin signal breadth. Realistic gain +0.2-0.5 Sharpe and
   −20-35% MaxDD (the toy 3x claims are idealized). Fails when the primary
   signal is weak — ours is validated, so it fits.
2. **Cost-aware no-trade bands** on every model-driven position change
   (edge > λ·cost·|Δpos|, λ≈2). Cheapest, most-replicated win. We partially
   have this via rebalance-frac; formalize per-trade expectancy.
3. **Boundary-aware OFI conditioning** — the best data-match to our capture:
   quarter-hour/top-of-hour opening imbalance (trade-tape only, exactly our
   OFI bars) predicts 4-12h returns (OOS R² 3.4%, independently replicated).
   ~0.5bp/boundary = below costs standalone; value is conditioning + entry
   timing (fire entries after the boundary burst, not at :00).
4. **Funding/OI crowding risk-gate** (not alpha): z(funding,30d) + z(ΔOI,24h)
   + taker-flow-variance compression → cap size in the crowded direction.
   BIS: high carry PREDICTS crashes. Cascade timing prediction: dead (no
   event-invariant precursor in 7 cascades) — gate, don't predict.
5. **Process hardening:** CPCV beats walk-forward (demonstrated in controlled
   setting — WF was the WORST scheme tested); DSR indexed to true trial count;
   feature-stability screen (top-k in ≥70% of folds); decay monitor — momentum
   factor half-lives collapsed 84 → 12 months post-2020, so a 90d live-vs-
   backtest Sharpe tripwire with a pre-registered retirement threshold.

**Dead ends (do not build):** time-series foundation models for returns
(Chronos/TimesFM: negative OOS R², lose to LightGBM in every honest benchmark);
DeepLOB-style models (no L2, wrong horizon); RL for sizing/alpha (seed variance
spans the claimed edge; FinRL's own self-audit); vanilla HMM regime gating
(flicker → turnover; jump models with persistence penalty if anything, and only
if they beat the vol-target baseline); pure online learning; hourly direction
classifiers alone (AUC ceiling ~0.60 → ~0 net).

## C. LLMs — replication record and the short list

1. **LLM trading agents: refuted.** FINSABER re-ran FinMem/FinAgent over 20y
   incl. delisted names: composite Sharpe −0.23 vs 0.70 buy-and-hold. "Profit
   Mirage": the reported alpha is pretraining leakage (backtests overlap the
   model's cutoff); collapses evaluated strictly post-cutoff. Live Alpha Arena:
   dispersion noise, no benchmark↔PnL correlation. Never let an LLM pick
   positions.
2. **LLM factor mining, naive: refuted at scale.** 200+ LLM-generated strategies
   through a trial-ledger with DSR/PBO: ZERO survivors. Critical warning for us:
   **deflation does NOT catch leakage** — a planted look-ahead oracle passed DSR
   at 1.00. Our PBO/DSR gate must be paired with structural point-in-time
   enforcement, never trusted alone. The one credible positive: LLM as
   hypothesis generator into a SEALED point-in-time evaluator with an
   append-only trial ledger (DSR indexed to proposed count, not tested count).
3. **News sentiment: real but small and decaying.** Fine-tuned LLMs beat FinBERT
   at classification by ~2pts; nobody shows that converts to net alpha at our
   horizon. If tested: self-archived feeds with RECEIPT timestamps (vendor
   archives create silent look-ahead), one weak feature among many.
4. **Event risk (CPI): the calendar needs NO LLM.** FOMC/CPI hours:
   BTC vol nearly doubles; NY Fed shows BTC ignores the surprise SIGN while vol
   spikes → flatten/widen around prints, never trade the direction.
   Machine-readable 2026 sources: BLS schedule page, OMB PFEI CY2026 PDF, Fed
   FOMC calendar (14:00 ET statements), BEA schedule, ForexFactory JSON
   (nfs.faireconomy.media/ff_calendar_thisweek.json — weekly fetch, UTC,
   impact tiers). Pattern: weekly cron → risk_windows table → no new entries
   [t0−30m, t0+60m] tier-1, reduce gross/widen stops.
   LLM's only role: unscheduled events (hacks, enforcement) as a de-risk-ONLY
   classifier — enum outputs, source allowlist, two-source corroboration,
   can only move risk DOWN, shadow-mode for a quarter to measure FP rate.
5. **Security is not hypothetical:** prompt injection flips trading-agent
   decisions in published red-team work (>84% attack success on tool-using
   agents). News inputs are attacker-writable. The down-only asymmetry plus
   enum-only outputs neutralizes most of the surface. Temp-0 ≠ reproducible:
   log every prompt+completion, replay from logs.
6. **Institutionally-endorsed LLM uses (grade A):** research code scaffolding,
   log/anomaly triage, post-trade narratives, literature monitoring, text→
   structured features. This session's own research pipeline is the pattern.

## D. Build order for us

1. **Macro-calendar risk windows** (no LLM): FF JSON + BLS/Fed reconciliation →
   flatten/no-entry windows around tier-1 prints. Prevents the CPI repeat.
   Evidence A, ~days of work. ← next build
2. **Meta-labeling gate** on tsm entries (LightGBM or logistic first; features
   above; CPCV + DSR + stability screen; shadow before live). Target: cut the
   bust rate without slowing passes — must prove itself in evalsim episodes.
3. **Boundary-aware OFI features** into the meta-labeler + entry timing after
   :00 bursts (our OFI capture matures daily).
4. **Crowding risk-gate** from funding/OI/flow-variance (funded mode).
5. **Champion/challenger harness**: challenger configs run shadow on live
   candles with zero capital; promote on realized net edge (AHL bandit pattern).
6. **Decay tripwire**: rolling 90d live-vs-evalsim expectation; pre-registered
   retirement threshold per signal.

Not building: LLM trading agent, TSFM return forecasts, RL sizing, DeepLOB,
naive LLM factor mining, cascade-timing prediction.

## E. Eval-mode note from the gate experiment

The stop-geometry gate + cooloff (flags default off) targets stop-out/re-enter
churn. evalsim verdict: in EVAL mode every brake costs passes/yr (none 50.3 vs
cooloff-2h 38.8 vs vol-gate 16.8) — fast-fail is the optimal eval policy. Deploy
gates ONLY on funded accounts, where the account is the asset.
