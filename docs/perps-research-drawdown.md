# Literature Sweep: Profit-per-Unit-Drawdown and Win Rate Under a Small Drawdown Budget

**Scope.** Sources on trading strategies and position-sizing frameworks whose explicit objective is maximizing profit at a high success rate under a small drawdown budget — filtered through our system: MyFundedPerps crypto perps, 3-4% daily loss limit (midnight-NY reset), 3-6% **static** max drawdown of starting balance, 8-12% profit target, ~3bps/fill + ~3bps/day holding cost, HFT banned, ~30 orders/min cap, 1m-multi-day horizons, OHLCV/trades/L2/funding/OI data. Already deployed: vol-targeted sizing, Grossman-Zhou cushion control, server-side stops, validated TSM edge (~1-2wk, DSR 0.92), lifecycle EV model.

**Verification note.** Every entry carries a link that was returned by live search and/or fetched directly during this sweep (2026-09-11). Author names marked "(not captured)" mean the publisher page blocked full metadata retrieval; the link itself is verified.

**Honest meta-finding.** There is **no academic literature on prop-firm evaluation economics** — searches for funded-trader / evaluation-challenge optimization return only practitioner blogs. The nearest formal analogs are (a) goal-reaching portfolio theory (Browne), (b) gambling theory on reaching a target before ruin (Dubins-Savage bold/timid play), and (c) hedge-fund high-water-mark contract theory. Our lifecycle EV model is ahead of anything published.

---

## Area 1 — Drawdown-constrained growth-optimal investing

### 1. Grossman & Zhou (1993) — "Optimal Investment Strategies for Controlling Drawdowns"
- **Venue:** Mathematical Finance 3(3), 241-276.
- **URL:** https://onlinelibrary.wiley.com/doi/abs/10.1111/j.1467-9965.1993.tb00044.x
- **Finding:** The seminal solution for maximizing long-run growth subject to wealth never dropping below a fraction α of its running maximum: invest proportionally to the *cushion* above the floor. The optimal exposure shrinks linearly as drawdown deepens and is a scaled Kelly fraction on the cushion.
- **Applicability:** **Already in use** (our cushion-based exposure control). One caveat we should encode: GZ assumes a *trailing* max-drawdown floor; our MLL is **static** (fraction of starting balance), which makes the cushion grow with profits — the GZ policy then says exposure should *ratchet up* as we bank gains. Klass & Nowicki (2005) showed GZ is not always optimal in discrete time ([link](https://www.sciencedirect.com/science/article/abs/pii/S0167715205001641)) — with discrete bars and jumps, keep a safety haircut on the cushion multiplier.

### 2. Kardaras, Obłój & Platen (2012) — "The numeraire property and long-term growth optimality for drawdown-constrained investments"
- **Venue:** arXiv (later Mathematical Finance).
- **URL:** https://arxiv.org/abs/1206.2305
- **Finding:** The growth-optimal strategy under a linear drawdown constraint exists, is unique, and is a **model-independent transformation of the unconstrained Kelly portfolio** — a dynamic fractional Kelly whose fraction depends only on current drawdown level. Formalizes "drawdown-modulated fractional Kelly" as *the* right functional form, not a heuristic.
- **Applicability:** **Methodology / validation.** Confirms the shape of what we already run; useful when re-deriving the exposure curve for the static-floor variant.

### 3. Busseti, Ryu & Boyd (2016) — "Risk-Constrained Kelly Gambling"
- **Venue:** Journal of Investing (arXiv preprint).
- **URL:** https://arxiv.org/abs/1603.06183
- **Finding:** Adds an explicit constraint **P(wealth ever drops below α) < β** to Kelly bet sizing and shows the drawdown-risk constraint becomes a single convex constraint (a bound on E[W^-λ]), solvable exactly with cvxpy for discrete bet outcomes. Strictly dominates naive fractional Kelly for the same ruin probability: you keep more growth per unit of ruin risk.
- **Applicability:** **Directly usable — top pick.** Our per-trade situation is exactly theirs: discrete outcome distribution (win rate + payoff from backtest), absorbing floor (daily limit / MLL), want max growth s.t. P(breach) ≤ chosen budget. Replaces ad-hoc fraction with a principled one.

### 4. Chekhlov, Uryasev & Zabarankin (2003/2005) — "Drawdown Measure in Portfolio Optimization"
- **Venue:** Int. J. Theoretical and Applied Finance 8(1), 13-58.
- **URL:** https://papers.ssrn.com/sol3/papers.cfm?abstract_id=544742 (paper PDF: https://www.math.columbia.edu/~chekhlov/ChekhlovUryasevZabarankin--03-2004.pdf)
- **Finding:** Defines Conditional Drawdown-at-Risk (CDaR) — the CVaR of the drawdown distribution — containing max drawdown and average drawdown as limits, and shows portfolio optimization with CDaR constraints is a linear program.
- **Applicability:** **Methodology.** If/when we run multiple concurrent strategies (TSM + intraday), CDaR-constrained weight allocation is the right portfolio layer; Calmar/MAR optimization is the single-path special case.

### 5. Browne (1999) — "Reaching Goals by a Deadline" + "Beating a Moving Target"
- **Venue:** Advances in Applied Probability / working papers, Columbia.
- **URLs:** https://doi.org/10.2139/ssrn.703 ; https://papers.ssrn.com/sol3/papers.cfm?abstract_id=8362
- **Finding:** Solves in closed form the policy maximizing **P(portfolio gains +X% before losing -Y%)** (and with deadlines). Key structural results: with a genuine positive edge and *no deadline*, the probability-maximizing policy is moderate constant-proportion exposure (timid play); aggression is only optimal when the game is unfavorable or a deadline binds — then the policy behaves like buying a digital option, betting bigger when behind schedule.
- **Applicability:** **Directly usable.** This is the formal "hit +9% before -4%" machinery for the eval phase. Consistent with classical Dubins-Savage gambling theory (bold play optimal only for *subfair* games; timid play optimal when the edge is positive): **eval speedrunning with oversized bets lowers pass probability when you have a real edge** — speed is bought with pass-rate, which our lifecycle EV model can now price explicitly.

### 6. Hsieh & Barmish (2017) — "On Drawdown-Modulated Feedback Control in Stock Trading"
- **Venue:** IFAC World Congress / IFAC-PapersOnLine.
- **URL:** https://arxiv.org/abs/1710.01503 (journal: https://www.sciencedirect.com/science/article/pii/S2405896317303087)
- **Finding:** A feedback gain of the form K·(d* − d(t))/(1 − d*) guarantees drawdown never exceeds d* **almost surely, model-free** — no distributional assumptions, works path-by-path. Gives the exact functional form for scaling exposure into a hard drawdown wall.
- **Applicability:** **Directly usable.** Strengthens our cushion control from "statistical" to "guaranteed" (up to gap risk/slippage, which server-side stops partially cover). Set d* strictly inside the 3-6% MLL to leave a gap-risk buffer.

### 7. Hsieh (2023) — "On Data-Driven Drawdown Control with Restart Mechanism in Trading"
- **Venue:** arXiv (ACC-style control venue).
- **URL:** https://arxiv.org/abs/2303.02613
- **Finding:** Pure drawdown modulation acts like a stop-loss and can strand the system at near-zero exposure after a loss; adding a **data-driven restart** (periodically resetting the drawdown reference and re-tuning gain) recovers performance, validated on equity ETFs and crypto with transaction costs.
- **Applicability:** **Directly usable.** Maps one-to-one onto the midnight-NY daily-loss reset: run the modulation against the *daily* budget and restart at reset; the static MLL remains the outer envelope. Cheap to implement on top of what we have.

### 8. Nielsen (2013) — "The Kelly growth optimal strategy with a stop-loss rule"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/1311.2550
- **Finding:** Derives (via a simplification of the HJB equation) the growth-optimal policy when a periodically-reset stop-loss floor is imposed; the optimal exposure again scales with distance to the floor, and periodic resetting materially changes the policy versus a permanent floor.
- **Applicability:** **Methodology.** The "periodically reset floor" is precisely the daily loss limit; useful reference when deriving our daily-budget exposure curve analytically.

### 9. Hsieh (2020) — "On Feedback Control in Kelly Betting: An Approximation Approach"
- **Venue:** arXiv / IEEE.
- **URL:** https://arxiv.org/abs/2004.14048
- **Finding:** Control-theoretic approximation for Kelly betting when the return distribution is only partially known; provides tractable feedback laws with performance bounds rather than assuming the true edge is known.
- **Applicability:** **Methodology.** Bridges Area 1 and Area 4: sizing as feedback control under model uncertainty.

---

## Area 2 — RL / optimal control with explicit drawdown or risk penalties

### 10. Sun et al. (2022) — "DeepScalper: A Risk-Aware Reinforcement Learning Framework to Capture Fleeting Intraday Trading Opportunities"
- **Venue:** CIKM 2022.
- **URL:** https://arxiv.org/abs/2201.09058 (ACM: https://dl.acm.org/doi/10.1145/3511808.3557283)
- **Finding:** Intraday RL agent with (a) a **hindsight bonus** so myopic minute-level actions get credit against the whole-day trajectory, and (b) a **risk-aware auxiliary task** (predicting near-term volatility) that regularizes the policy. Beats baselines on 3 years of Chinese index/bond futures.
- **Honest assessment:** Futures, not crypto; costs modeled but thin; no public code; results are before the field's later replication crisis (see #11). The two ideas (hindsight credit assignment, vol-prediction auxiliary head) are portable even if the headline numbers aren't.
- **Applicability:** **Feature/methodology.** If we ever train an intraday policy, these two components are the transferable part — not the architecture.

### 11. Gort, Liu et al. (2022) — "Deep Reinforcement Learning for Cryptocurrency Trading: Practical Approach to Address Backtest Overfitting"
- **Venue:** arXiv (AAAI workshop lineage; FinRL group).
- **URL:** https://arxiv.org/abs/2209.05559
- **Finding:** Frames DRL agent selection as hypothesis testing on the probability of backtest overfitting; on 10 crypto pairs, **most trained agents are rejected as overfit**, and rejecting them improves live-period performance. Effectively a negative result about the published crypto-DRL literature: optimistic backtests largely do not survive.
- **Applicability:** **Methodology — prominently negative.** Whatever we do with RL, this gate (plus our DSR discipline) is mandatory. Also reads as evidence *against* allocating effort to end-to-end RL given our small drawdown budget.

### 12. Cui, Ding, Jin & Zhang (2023) — "Portfolio constructions in cryptocurrency market: A CVaR-based deep reinforcement learning approach"
- **Venue:** Economic Modelling 119, 106078.
- **URL:** https://www.sciencedirect.com/science/article/abs/pii/S0264999322003157
- **Finding:** DRL portfolio weights optimized against a CVaR objective on 2015-2021 crypto data; CVaR-DRL beats mean-variance and plain DRL especially through shock periods (COVID crash), i.e., tail-aware training measurably reduces drawdown participation.
- **Honest assessment:** Daily-rebalance portfolio setting, not trade-level; transaction-cost treatment light; 2015-2021 sample is regime-friendly to long-crypto. Direction of result (train against tail measure, not variance) is the durable part.
- **Applicability:** **Feature.** CVaR as training/selection objective for any learned component; not a strategy source.

### 13. Benhenda (2025) — "FinRL-DeepSeek: LLM-Infused Risk-Sensitive Reinforcement Learning for Trading Agents"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/2502.07393
- **Finding:** Extends CVaR-PPO with LLM-generated risk and recommendation signals injected into both policy and risk estimator; modest improvements on Nasdaq-100 over plain CVaR-PPO.
- **Honest assessment:** Equities, index-level, marginal gains, heavy infrastructure; the reusable bit is the clean open-source CVaR-PPO implementation, not the LLM garnish.
- **Applicability:** **Dead here** as a strategy; **methodology** as a reference CVaR-PPO codebase.

### 14. Qin et al. (2023) — "EarnHFT: Efficient Hierarchical Reinforcement Learning for High Frequency Trading"
- **Venue:** arXiv (AAAI 2024).
- **URL:** https://arxiv.org/abs/2309.12891
- **Finding:** Hierarchical agent: a router picks among low-level policies each trained for a specific market *regime* (bull/bear/choppy) on second-level crypto data; the hierarchy, not the low-level RL, drives most of the gain.
- **Applicability:** **Dead here** (HFT banned; second-level data/order-rate infeasible under 30 orders/min). **Methodology** worth stealing: regime-router over specialist sub-strategies at our 1m+ horizons.

---

## Area 3 — High-win-rate structures and their tail costs

### 15. Kaminski & Lo (2014) — "When Do Stop-Loss Rules Stop Losses?"
- **Venue:** Journal of Financial Markets 18, 234-254.
- **URLs:** https://papers.ssrn.com/sol3/papers.cfm?abstract_id=968338 ; https://www.sciencedirect.com/science/article/abs/pii/S138641811300030X
- **Finding:** Defines the "stopping premium": under a random walk, **any** stop-loss rule strictly lowers expected return; under momentum (positive serial correlation) or regime-switching, stops add value (their empirical case: +50-100bp/month during stop-out periods). The sign of the stop's value equals the sign of conditional autocorrelation after a loss.
- **Applicability:** **Directly usable.** Our stops on the TSM (momentum) book are theoretically on the right side; the same stops applied to any mean-reversion book would *tax* expectancy. Stop policy must be per-strategy, not global.

### 16. Lo & Remorov (2017) — "Stop-loss strategies with serial correlation, regime switching, and transaction costs"
- **Venue:** Journal of Financial Markets 34, 1-15.
- **URLs:** https://www.sciencedirect.com/science/article/abs/pii/S1386418117300472 ; https://doi.org/10.2139/ssrn.2695383
- **Finding:** Closed-form impact of stop rules with serial correlation, regimes, and costs; empirically on US stocks, **tight stops underperform buy-and-hold because of trading-cost churn**, and outperformance requires sufficiently high return autocorrelation. Quantifies exactly how tight is too tight.
- **Applicability:** **Directly usable.** Calibrate stop distance against measured autocorrelation at our holding horizon and 6bps round-trip + funding; gives a formal answer to "does tightening stops help" — only above an autocorrelation threshold.

### 17. Chen, Chen & Jang (2025) — "Dynamic Grid Trading Strategy: From Zero Expectation to Market Outperformance"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/2506.11921
- **Finding:** Proves the traditional grid strategy has **expected return ≈ zero pre-cost** under standard (GBM-type) assumptions — the famous high win rate of grid fills is exactly offset by trapped-inventory losses when price trends away. Their fix (dynamically resetting the grid) outperforms on BTC/ETH 2021-2024 minute data, i.e., all the value is in the reset/trend-handling logic, not the grid.
- **Applicability:** **Dead here as a strategy** (trapped inventory is a direct MLL breach machine on a 3-6% static floor), but the cleanest formal statement of *where grid risk hides*. Negative result to keep visible.

### 18. (authors on page — not captured) (2026) — "ML-Augmented High-Frequency Grid Trading: Strategy-Embedded Labeling, Soft Martingale Execution, and Drawdown Dichotomy Quantification"
- **Venue:** Algorithms 19(6), 442 (MDPI).
- **URL:** https://doi.org/10.3390/a19060442
- **Finding:** Introduces the **Drawdown Dichotomy Ratio (DDR)** — a scalar quantifying the gap between *floating* (open-equity) and *realized* drawdown in martingale/grid-family systems — and shows sub-linear ("soft") martingale scaling cuts cumulative exposure ~63% vs classic 2× doubling while keeping most of the hit rate. Formalizes that these systems' reported win rates hide risk in unrealized drawdown.
- **Applicability:** **Feature.** MyFundedPerps computes limits on *equity including floating P&L*, so DDR-style accounting is exactly the metric our risk monitor should track for any position-scaling logic. As a strategy family: still dead here.

### 19. Kitron & Wengrowicz (2026) — "Short-horizon mean reversion in cryptocurrency markets: a matched cross-market measurement"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/2608.21888
- **Finding:** At 15-minute horizons, 90% of 183 Binance pairs show significant *directional* reversal (sign-based, not magnitude) vs 2.7% of US stocks — a pervasive, persistent statistical effect since 2021. **But the gross edge peaks near ~1.3bp per trade against ~5bp round-trip costs.**
- **Applicability:** **Negative result — prominent.** Sub-hour mean-reversion scalping in crypto is statistically real and economically dead at taker fees; at our 3bps/fill (6bps round trip) it is even deader. Kills the "high-win-rate scalper" branch unless the signal is used passively (as an entry-timing overlay on trades we were making anyway — where it's free).

### 20. Li, Laryea & Ihlamur (2026) — "Optimal Stop-Loss and Take-Profit Parameterization for Autonomous Trading Agent Swarm"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/2604.27150
- **Finding:** Empirical sweep over exit parameterizations on 900+ live crypto trades: tighter stop-losses, **faster profit-taking, and closer trailing stops** improved risk-adjusted performance vs their production settings; they explicitly flag distortion from an anomalous market episode and re-run on randomized samples.
- **Honest assessment:** Small sample, one system, low rigor — treat as anecdote-grade. But it is the only post-2020 crypto-specific empirical study of TP/SL asymmetry we found, and its direction (faster profit-taking under a drawdown-sensitive objective) matches the static-MLL logic below.
- **Applicability:** **Feature / weak evidence** for small-target-fast-TP design in a drawdown-budgeted account.

### 21. Baviera & Santagostino Baldi (2017) — "Stop-loss and Leverage in optimal Statistical Arbitrage with an application to Energy market"
- **Venue:** arXiv (Int. J. Theoretical and Applied Finance).
- **URL:** https://arxiv.org/abs/1706.07021
- **Finding:** For an OU (mean-reverting) underlying, derives optimal leverage and entry/exit levels **as explicit functions of the stop-loss level**, using first-passage and first-exit time distributions; long-run return is an elementary function of the stop. The stop is priced into the strategy, not bolted on.
- **Applicability:** **Methodology — high value.** This is the FPT toolkit for computing exact win rate / expectancy / time-in-trade of any barrier design (TP, SL, time-out) under a fitted drift+noise model. Reusable for our TP/SL asymmetry question with our fee stack plugged in.

### 22. Leung & Zhang (2019) — "Optimal Trading with a Trailing Stop"
- **Venue:** arXiv / SSRN (Applied Mathematics & Optimization lineage).
- **URLs:** https://arxiv.org/abs/1701.03960 ; https://papers.ssrn.com/sol3/papers.cfm?abstract_id=2895437
- **Finding:** Solves optimal liquidation (and entry) when a trailing stop is attached, under GBM and exponential OU: characterizes when the optimal policy is "let the trailing stop take you out" vs "take profit at a fixed boundary above." Under mean reversion, voluntary profit-taking dominates; under drift, trailing stops earn their keep.
- **Applicability:** **Directly usable** for exit design on the TSM book: theory says trailing stops are the right exit family for a drifting (trending) signal, and it computes the optimal trail width given vol — one of the few formal answers to "lock gains vs let run."

---

## Area 4 — Bet sizing when the edge estimate is noisy

### 23. Baker & McHale (2013) — "Optimal Betting Under Parameter Uncertainty: Improving the Kelly Criterion"
- **Venue:** Decision Analysis 10(3), INFORMS.
- **URL:** https://pubsonline.informs.org/doi/abs/10.1287/deca.2013.0271
- **Finding:** When the win probability is *estimated*, raw Kelly systematically overbets; the growth-optimal fix is a **shrinkage factor on the Kelly fraction that increases with estimator variance**, with a closed-form "back-of-envelope" approximation. Validated in simulation and tennis-betting data; the noisier the edge, the smaller the correct bet — over and above fractional-Kelly conservatism.
- **Applicability:** **Directly usable — this is the DSR-0.92 answer.** Feed the standard error of our per-trade edge (from the backtest sample size) into their shrinkage; it converts "we're only ~92% sure the edge is real" into a specific sizing haircut instead of a vibe.

### 24. MacLean, Thorp & Ziemba (2010/2011) — "The Kelly Capital Growth Investment Criterion" / "Good and bad properties of the Kelly and fractional Kelly criteria"
- **Venue:** World Scientific handbook; Quantitative Finance.
- **URLs:** https://papers.ssrn.com/sol3/papers.cfm?abstract_id=1797366 ; https://www.worldscientific.com/doi/10.1142/9789811285530_0015
- **Finding:** The canonical treatment: full Kelly maximizes asymptotic growth and minimizes expected time to large goals, but has brutal short-term drawdown distributions and **extreme sensitivity to mean-estimate error** (the "bad properties"); fractional Kelly trades growth for a hyperbolic improvement in drawdown quantiles.
- **Applicability:** **Anchor / already internalized.** The specific reusable table: their drawdown-quantile-vs-fraction tradeoffs justify sitting at ~0.2-0.4× Kelly for a 3-6% budget on crypto vol.

### 25. Bailey & López de Prado (2014) — "The Deflated Sharpe Ratio: Correcting for Selection Bias, Backtest Overfitting and Non-Normality"
- **Venue:** Journal of Portfolio Management 40(5).
- **URLs:** https://papers.ssrn.com/sol3/papers.cfm?abstract_id=2460551 ; https://www.davidhbailey.com/dhbpapers/deflated-sharpe.pdf
- **Finding:** DSR deflates the observed Sharpe by the expected maximum Sharpe under multiple trials and by non-normality (skew/kurtosis penalty), producing the probability the true Sharpe exceeds zero.
- **Applicability:** **Already in use** (our DSR 0.92). Included as the anchor connecting Area 4 sizing to our validation pipeline: DSR is the input, Baker-McHale shrinkage is the actuator.

---

## Area 5 — Intraday/short-horizon crypto effects at retail-accessible frequencies

### 26. Shen, Urquhart & Wang (2022) — "Bitcoin intraday time series momentum"
- **Venue:** Financial Review 57(2), 319-344.
- **URLs:** https://onlinelibrary.wiley.com/doi/abs/10.1111/fire.12290 (accepted MS: https://centaur.reading.ac.uk/100181/)
- **Finding:** Defining "sessions" by trading volume (since BTC has no open/close), the first half-hour return positively predicts the last half-hour return; predictability is strongest on high-volume/high-volatility sessions, and reported **breakeven transaction costs are well above typical taker fees** — one of the few intraday crypto effects claimed to survive costs in a refereed journal.
- **Applicability:** **Directly usable candidate.** An intraday TSM sleeve is philosophy-compatible with our validated multi-day TSM; horizon (30m-24h), data (OHLCV), and order rate all fit. Must be re-validated post-2021 and against 6bps + funding before it earns risk.

### 27. Dobrynskaya (2021, upd. 2024) — "Cryptocurrency Momentum and Reversal"
- **Venue:** SSRN working paper (HSE); published version in Journal of International Financial Markets lineage.
- **URL:** https://papers.ssrn.com/sol3/papers.cfm?abstract_id=3913263
- **Finding:** Across ~2,000 coins 2014-2020: positive momentum at 2-4 week horizons, significant reversal beyond ~1 month. Brackets our TSM edge from both sides: the 1-2wk sweet spot is real in the cross-section, and holding past ~4 weeks flips sign.
- **Applicability:** **Feature.** Supports a hard max-holding-period on the TSM book — a free win-rate improvement given the 3bps/day holding cost.

### 28. Anastasopoulos, Gradojevic, Liu, Maynard & Tsiakas (2026) — "Order flow and cryptocurrency returns"
- **Venue:** Journal of Financial Markets.
- **URLs:** https://www.sciencedirect.com/science/article/pii/S1386418126000029 (open working paper: https://www.efmaefm.org/0EFMAMEETINGS/EFMA%20ANNUAL%20MEETINGS/2025-Greece/papers/OrderFlowpaper.pdf)
- **Finding:** Signed order flow has strong contemporaneous and predictive content for crypto returns, with a **transitory component that reverses short-term** and a permanent component; lagged flow relates positively to returns before partial reversal. I.e., aggressive-flow bursts systematically overshoot.
- **Applicability:** **Feature — win-rate raiser.** We have trades/L2 data: a CVD/flow-imbalance filter on entries (fade transitory bursts, join permanent flow) is a documented, cost-free overlay on existing signals.

### 29. Cheng, Deng, Wang & Yu (2021) — "Liquidation, Leverage and Optimal Margin in Bitcoin Futures Markets"
- **Venue:** arXiv (later Journal of Futures Markets lineage).
- **URL:** https://arxiv.org/abs/2102.04591
- **Finding:** Forced liquidations are huge and asymmetric (daily long liquidations ≈ 3.5% of open interest vs 1.9% short); liquidated accounts trade at ~60× average leverage; extreme-value analysis of the margin needed to cap liquidation probability.
- **Applicability:** **Feature.** Baseline empirical anatomy of the liquidation flow we'd be fading; the long/short asymmetry implies post-cascade reversion setups are more frequent on the long-liquidation side.

### 30. Garcia Seuma (2026) — "Where does the criticality live? Early-warning signals are event-heterogeneous across seven crypto-perpetual liquidation cascades"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/2607.27070
- **Finding:** Across seven BTC perp cascades 2022-2025 (incl. Oct 10, 2025, ~$19B): endogenous-buildup cascades show critical-slowing-down signatures in price/leverage *before* the event, while news-shock cascades show none — a two-type taxonomy. Companion work ([arXiv:2608.03616](https://arxiv.org/abs/2608.03616)) locates the cascade "engine" in the liquidity sector, not price memory.
- **Honest assessment:** No tradeable post-cascade reversal result is documented in either paper — the *reversion after cascade* trade remains folklore; these give detection/typing, not the exit edge.
- **Applicability:** **Feature.** (a) Early-warning as a de-risking trigger (flatten/shrink before endogenous cascades — drawdown avoided is profit under our budget); (b) cascade-type classifier for whether a reversion attempt is even plausible.

### 31. Algieri, Lawuobahsumo, Leccadito & Zahid (2025) — "Calendar effects on returns, volatility and higher moments: Evidence from crypto markets"
- **Venue:** North American Journal of Economics and Finance 79.
- **URL:** https://www.sciencedirect.com/science/article/pii/S1062940825000816
- **Finding:** Day-of-week, weekend, and holiday anomalies exist in crypto not only in means but in **variance, skewness and kurtosis** (ARCD model, 8 majors); weekend distributions are fatter-tailed and more skewed, not just thinner.
- **Applicability:** **Feature.** Justifies calendar-conditional risk budgets: cut size into weekends (fatter tails per unit of expected edge burns drawdown budget inefficiently) rather than hunting a weekend return edge.

### 32. Wang, Liu & Hsu (2020) — "Time-of-day periodicities of trading volume and volatility in Bitcoin exchange: Does the stock market matter?"
- **Venue:** Finance Research Letters 34, 101243.
- **URL:** https://www.sciencedirect.com/science/article/abs/pii/S1544612319301904
- **Finding:** BTC intraday volume/realized-variance follows a reverse-V tied to European/US equity hours — highest activity, volatility and tightest spreads in US hours.
- **Applicability:** **Feature.** Session-aware vol targeting (our vol-targeted sizing should use time-of-day vol curves, not rolling constants) and cheapest-execution windows for entries.

### 33. He, Manela, Ross & von Wachter (2022) — "Fundamentals of Perpetual Futures"
- **Venue:** SSRN working paper (widely cited; JFE lineage).
- **URL:** https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4301150
- **Finding:** Derives no-arbitrage perp prices (perp price = spot + PV of expected funding stream) and bounds under trading costs; documents that crypto perp deviations from these bounds are large and the implied arb earns high Sharpe historically.
- **Applicability:** **Methodology.** The pricing identity makes funding a *forecastable cost/return term* in our EV per trade; even without arbing it, expected funding over the intended holding period belongs in the entry filter next to the 3bps/day platform cost.

### 34. Werapun, Karode, Suaboot, Arpornthip & Sangiamkul (2025) — "Exploring risk and return profiles of funding rate arbitrage on CEX and DEX"
- **Venue:** Blockchain: Research and Applications.
- **URL:** https://www.sciencedirect.com/science/article/pii/S2096720925000818
- **Finding:** Delta-neutral funding harvesting: on DEXs (Drift, ApolloX) reported Sharpe 6.5-23.6, but on the CEXs (Binance, BitMEX) the same strategy shows **negative Sharpe (-7.3, -7.9) after costs** in their sample — the classic carry is no longer free money on major venues.
- **Applicability:** **Mostly dead here** (single-venue paper account can't run the two-leg neutral trade anyway); included as the honest number against "just harvest funding," and as support for #33's use of funding as a *signal/cost input* instead.

### 35. (2026) — "When Does Order Flow Matter? State-Dependent L2 Liquidity-State Transitions in Crypto Futures"
- **Venue:** arXiv.
- **URL:** https://arxiv.org/abs/2607.09230
- **Finding:** On Binance BTC/ETH perps 2023-2026 with top-20 L2 depth: around events, the **pre-event L2 liquidity state is the first-order predictor** of what happens next; order flow adds value only layered on the liquidity state, not standalone.
- **Applicability:** **Feature.** We have L2: a coarse liquidity-state classifier (thin/normal/thick, imbalance) as a gate on intraday entries is implementable at 1m granularity and attacks win rate directly.

---

## Area 6 — Profit-taking and trailing stops under an absorbing floor

*(Core formal entries: #5 Browne, #21 Baviera FPT toolkit, #22 Leung-Zhang; plus the following synthesis.)*

### 36. Drechsler (2014) — "Risk Choice under High-Water Marks"
- **Venue:** Review of Financial Studies 27(7) (NYU working paper).
- **URL:** https://archive.nyu.edu/bitstream/2451/31320/2/Risk_Choice_HWM.pdf
- **Finding:** For a manager paid on performance above a high-water mark with termination at a lower boundary — structurally the funded-account payoff: convex above, absorbing below — optimal risk-taking **falls as the account approaches the termination boundary and rises with distance from it**; the option-like "gamble when underwater" intuition is wrong when continuation value (future payouts) is significant.
- **Applicability:** **Methodology — direct structural analog.** A funded account with recurring payouts has large continuation value, so the formal answer to "our static-MLL world flips classic advice" is: yes — **bank profits early to grow the cushion (which raises optimal size later), and never gamble near the floor**, because blowing the account destroys the whole payout stream. Matches and formalizes our eval-speedrun vs funded-extraction split.

**Synthesis on the flip question (formal, from #5/#21/#22/#36).** Classic "let winners run" assumes no absorbing floor. With a static MLL: (i) each banked dollar *permanently* enlarges the cushion (floor doesn't trail), so realized profit has extra option value — this formally tilts exits toward **faster profit-taking than the no-floor optimum**, especially early in the account's life; (ii) once the banked cushion exceeds the MLL band (~1× the 3-6% budget), the floor is effectively dead capital and exit policy should revert to the unconstrained optimum (trailing stops on trend trades per Leung-Zhang); (iii) the FPT machinery in Baviera-Baldi computes the exact TP/SL pair maximizing P(hit target before floor) per trade given our fee stack — small-target/wide-stop raises win rate but concentrates tail loss against the *daily* limit, so the barrier budget must be solved jointly with the daily reset, not per-trade.

---

## Top 8 Actionable Items (ranked by expected profit-per-unit-drawdown gain ÷ effort)

| # | Item | Source(s) | What to do | Data needs | Effort |
|---|------|-----------|-----------|------------|--------|
| 1 | **Shrunken Kelly for a DSR-0.92 edge** | Baker-McHale (#23), MTZ (#24) | Compute edge-estimate SE from backtest sample; apply their closed-form shrinkage to the Kelly fraction feeding vol-targeted size. Converts statistical doubt into a number. | Existing backtest trade log | Low (days) |
| 2 | **Risk-constrained Kelly sizing as a convex program** | Busseti-Ryu-Boyd (#3) | Replace fixed fraction with max-growth sizing s.t. P(breach daily limit) ≤ β and P(breach MLL) ≤ β'; discrete outcome distribution from trade history; cvxpy. | Trade P&L distribution per setup | Low-Med (1-2 wk) |
| 3 | **Daily-reset drawdown modulation with restart** | Hsieh & Barmish (#6), Hsieh (#7), Nielsen (#8) | Run the guaranteed-drawdown feedback gain against the *daily* 3-4% budget, restart at midnight NY; static MLL as outer envelope with gap buffer. Mostly re-parameterizing existing cushion control. | None new | Low |
| 4 | **Goal-reaching exposure schedule for eval vs funded phases** | Browne (#5), Drechsler (#36) | Solve P(+9% before −4%) as a function of exposure under our edge; expected finding: lower size → higher pass probability, and speedrun is a priced tradeoff. Feed into lifecycle EV model; separately derive funded-phase "bank early, then loosen" exit schedule. | Lifecycle EV model params | Medium |
| 5 | **Stop distance calibrated to serial correlation, per strategy** | Kaminski-Lo (#15), Lo-Remorov (#16) | Measure conditional autocorrelation at TSM holding horizon; tighten stops only where autocorrelation clears their cost threshold at 6bps RT; never apply momentum-book stops to reversion entries. | OHLCV (have) | Medium |
| 6 | **Per-trade TP/SL barrier optimization via first-passage times** | Baviera-Baldi (#21), Leung-Zhang (#22), swarm study (#20) | Fit drift+noise per setup; compute exact win-rate/expectancy surface over (TP, SL, time-out) incl. fees+funding; solve jointly with daily budget. Expect: faster TP early in account life, trailing stops on TSM once cushion banked. | OHLCV + fee model (have) | Medium |
| 7 | **Order-flow / L2-state entry gating** | Anastasopoulos et al. (#28), L2-states (#35), Cheng et al. (#29) | CVD-burst fade + liquidity-state gate as a filter on existing signals (no new strategy): documented transitory-flow reversal raises hit rate at zero extra fee cost. | Trades + L2 (have) | Med-High |
| 8 | **Intraday (session) TSM sleeve + calendar/session risk budgets** | Shen et al. (#26), Algieri et al. (#31), Wang et al. (#32) | Re-validate volume-defined session momentum on post-2021 perp data net of 6bps+funding; independently, move vol targeting to time-of-day vol curves and cut weekend size (fat tails per unit edge). | 1m OHLCV (have) | Med-High |

## Negative results and surprises (keep these visible)

1. **Sub-hour mean-reversion scalping is real and dead:** ~1.3bp gross edge vs ≥5bp round-trip on Binance pairs (#19). At our 6bps RT it's strictly dead as a standalone; only usable as passive entry timing.
2. **Grid trading has zero pre-cost expectation under GBM** (#17); its high win rate is floating-drawdown risk in disguise, now formally measurable (DDR, #18). On a 3-6% static MLL with floating-equity accounting, grid/martingale families are disqualified by construction.
3. **CEX funding-rate carry printed negative Sharpe after costs** in the most recent empirical study (#34) — "harvest funding" is not a fallback; funding's value to us is as a forecastable cost/signal term (#33).
4. **Most published crypto-DRL results are overfit** by the field's own hypothesis-testing standard (#11); risk-penalized RL earns "methodology" status at best under our budget.
5. **The bold-play surprise:** with a genuine positive edge, probability-of-passing is *maximized by small bets* (Browne #5; Dubins-Savage logic) — oversizing an eval buys speed with pass-rate. Aggression is only optimal without an edge or against a deadline (MFFU evals have no deadline, but the 3bps/day holding cost acts as a weak one).
6. **Tight stops usually cost money** (churn tax) unless serial correlation is high (#16) — yet the one crypto-native empirical study (#20) favored tighter stops and faster TP; the reconciliation is regime- and cost-dependence, which item 5/6 above resolve with our own data rather than either paper's setting.
7. **Static MLL flips "let winners run" only early:** formally, banked profit permanently grows the cushion, so take profit faster until banked gains ≈ the MLL band, then revert to trailing-stop exits (synthesis in Area 6, backed by #5/#21/#22/#36).
8. **No academic literature exists on prop-firm evaluations.** The closest formal machinery is goal-reaching control + high-water-mark contract theory; our lifecycle EV model appears to be novel territory.
