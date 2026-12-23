# Post-2020 Research on Trading Crypto Perpetual Futures — Literature Sweep

**Compiled:** 2026-09-11.
**Purpose:** distill post-2020 academic and serious practitioner research into what is actually usable for a systematic trading system on **MyFundedPerps** (prop-firm paper platform).

**Platform economics every verdict is filtered through:**

- Fills simulated at mark ± 0.8–2 bps fixed slippage (high-OI crypto); limit fills against displayed depth; anti-arbitrage delay; HFT/latency arb banned; ~30 order-writes/min.
- Fees: crypto **3 bps per fill** (maker == taker) → ~6 bps round trip per leg, ~8–10 bps including slippage. FX 0.25 bps, indices 0.5 bps.
- Holding cost: flat house swap, crypto **3 bps/day charged hourly on BOTH long and short**. Real venue funding does **not** hit P&L → **funding-carry strategies are structurally dead here**, but funding & OI remain available as *signals*.
- Data: 1s–1d OHLCV, trades tape, L2 snapshots, mark/mid/last, open interest, funding rates. Signal horizons 1 min – multi-day.
- Risk rules: 3% daily loss limit (resets midnight NY), static max DD 3–6%, profit target 9–12% realized → **barrier-hitting math and drawdown-constrained sizing matter as much as alpha**.

**Verdict legend:** `DIRECT` = directly usable · `FEATURE` = usable as feature/input · `DEAD` = dead on this platform · `METHOD` = methodology only.

All URLs below were verified to resolve to the named work at compile time. Negative results are included deliberately and flagged **[NEGATIVE RESULT]** — on a 6–10 bps round-trip platform they are load-bearing.

---

## 1. Cross-sectional factors in crypto

**Common Risk Factors in Cryptocurrency** — Yukun Liu, Aleh Tsyvinski, Xi Wu. *Journal of Finance* 77(2), 2022 (SSRN 2019).
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=3379131) · [Journal](https://onlinelibrary.wiley.com/doi/abs/10.1111/jofi.13119)
The canonical crypto factor paper: a three-factor model — crypto market, **size**, and **momentum** (1–4 week formation) — prices the cross-section; ten characteristic-sorted long-short strategies earn sizable excess returns and are all absorbed by the three factors. Establishes that crypto momentum is a *short-horizon* (weeks, not months) phenomenon, unlike equities.
**Verdict: DIRECT.** Weekly-formation cross-sectional momentum and size sorts across hundreds of perps are implementable with daily candles; at weekly rebalance the ~12 bps round-trip pair cost plus ~6 bps/day combined swap drag on a long+short pair is small relative to reported spreads (several %/week), though thin-OI small coins fall outside the 0.8–2 bps slippage tier.

**Risks and Returns of Cryptocurrency** — Yukun Liu, Aleh Tsyvinski. *Review of Financial Studies* 34(6), 2021.
[RFS](https://academic.oup.com/rfs/article-abstract/34/6/2689/5912024) · [SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=3226952)
Documents strong **time-series momentum**: current market return predicts returns 1–8 weeks ahead; investor-attention proxies (Google searches) also forecast returns; exposure to production-cost factors is rejected. The empirical anchor for both TSM and attention signals in crypto.
**Verdict: DIRECT.** Weekly-horizon TSM on the market factor needs only daily candles; turnover is low so fees are negligible; the flat swap (≈21 bps/week) is a real but survivable haircut on the documented effect sizes.

**Blockchain Characteristics and Cryptocurrency Returns** — Siddharth Bhambhwani, Stefanos Delikouras, George M. Korniotis. *J. of International Financial Markets, Institutions & Money*, 2023 (SSRN 2019).
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=3342842) · [Journal](https://www.sciencedirect.com/science/article/abs/pii/S1042443123000562)
The "value/fundamentals" line: computing power and network size (adoption) comove with prices and explain expected returns about as well as market/size/momentum factors. This is the closest thing crypto has to a value factor.
**Verdict: DEAD (data), METHOD otherwise.** On-chain network data is not in our platform feed; only worth revisiting if an external on-chain data pipeline is added, and the horizon (months) sits at the far edge of ours while paying 3 bps/day swap the whole time.

**Cryptocurrency Factor Momentum** — Christian Fieberg, Gerrit Liedtke, Daniel Metko, Adam Zaremba. *Quantitative Finance* 23(12), 2023.
[Journal](https://www.tandfonline.com/doi/abs/10.1080/14697688.2023.2269999)
Replicates **34 anomalies** on 3,900+ coins (2014–2022); past-winner factors beat past-loser factors with magnitudes comparable to equities; crucially, crypto factor momentum *originates from price momentum* and transfers to the factor level (opposite direction to equities), and factor autocorrelation concentrates in size and volatility anomalies.
**Verdict: FEATURE.** Useful as a meta-signal (rotate weight toward recently-working factors) on top of a cross-sectional engine; on its own it adds a layer of turnover that the 6 bps/fill-pair economics only justify at weekly+ rebalance.

**A Trend Factor for the Cross Section of Cryptocurrency Returns** — Christian Fieberg, Gerrit Liedtke, Thorsten Poddig, Thomas Walker, Adam Zaremba. *Journal of Financial and Quantitative Analysis* 60(7), 2025.
[Cambridge](https://www.cambridge.org/core/journals/journal-of-financial-and-quantitative-analysis/article/trend-factor-for-the-cross-section-of-cryptocurrency-returns/4C1509ACBA33D5DCAF0AC24379148178) · [SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4601972)
CTREND: combines 28 technical signals (7 SMAs of 3–200 days, oscillators, volume and volatility indicators) via ML into one trend signal on 3,000+ coins. Long-short quintile spread of **3.87%/week**, not subsumed by known factors, and — the key claim — **survives transaction costs and persists in big, liquid coins**.
**Verdict: DIRECT.** The single most implementation-ready cross-sectional result: inputs are pure OHLCV, the effect survives costs in exactly the large-cap universe where our 0.8–2 bps slippage tier applies, and weekly rebalance fits the order-rate cap trivially.

**Time-Series and Cross-Sectional Momentum in the Cryptocurrency Market: A Comprehensive Analysis under Realistic Assumptions** — Chulwoo Han, Byeongguk Kang, Jehyeon Ryu. SSRN WP 4675565, 2023. **[NEGATIVE RESULT]**
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4675565)
The honesty check on the two papers above: once transaction costs, intraday price fluctuation, and realistic portfolio mechanics are imposed, **many momentum portfolios get liquidated and many statistically significant returns become insignificant profits**. Time-series momentum evidence stays strong; **cross-sectional momentum evidence is weak** and concentrated in large winners.
**Verdict: DIRECT (as a design constraint).** Tells us to (a) prefer TSM over CS momentum as the core, (b) restrict CS sorts to large-cap high-OI names, and (c) backtest with our exact fee/swap schedule before believing any weekly-spread number.

---

## 2. Time-series momentum, trend following, volatility management

**Volatility-Managed Portfolios** — Alan Moreira, Tyler Muir. *Journal of Finance* 72(4), 2017. *(pre-2020 anchor)*
[Journal](https://onlinelibrary.wiley.com/doi/abs/10.1111/jofi.12513) · [SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=2659431)
Scaling exposure by inverse recent variance raises alphas and Sharpe ratios across factor portfolios because volatility spikes are not matched by proportional expected-return increases. The theoretical anchor for everything vol-managed in crypto.
**Verdict: DIRECT.** Inverse-variance sizing is the cheapest known Sharpe improvement, needs only our own candle data, and doubles as compliance machinery for the 3% daily loss limit.

**Bitcoin intraday time series momentum** — Dehua Shen, Andrew Urquhart, Pengfei Wang. *Financial Review* 57(2), 2022.
[Journal](https://onlinelibrary.wiley.com/doi/abs/10.1111/fire.12290) · [Open version](https://centaur.reading.ac.uk/100181/)
Adapts the equity "first half-hour predicts last half-hour" intraday TSM result to 24/7 Bitcoin using volume-defined sessions: returns of the highest-volume opening session positively predict the closing session; market-timing gains concentrate in downturns.
**Verdict: DIRECT.** Pure candle math at 30–60 min aggregation, one or two orders/day, and works within our fee tier; the session anchors should be re-estimated post-ETF (see Section 5).

**Cryptocurrency momentum has (not) its moments** — Klaus Grobys, James W. Kolari, Davide Sandretto, Syed Jawad H. Shahzad, Janne Äijö. *Financial Markets and Portfolio Management* 39(4), 2025. **[PARTIAL NEGATIVE]**
[Journal](https://link.springer.com/article/10.1007/s11408-025-00474-9)
Crypto momentum returns follow a power law with exponent α < 3 — i.e., **strategy variance is statistically undefined**; momentum suffers severe crashes and a single coin can wipe out portfolio significance. Volatility management helps mitigate crashes but does *not* fix the tail-risk problem.
**Verdict: DIRECT (as risk constraint).** With a hard 3–6% max DD, undefined-variance payoffs are the exact thing that kills an account: cap per-coin weight, cap gross exposure, and treat vol-scaling as necessary but not sufficient.

**Cryptocurrency market risk-managed momentum strategies** — Ao Yang. *Finance Research Letters*, 2025.
[Journal](https://www.sciencedirect.com/science/article/abs/pii/S1544612325011377)
Barroso–Santa-Clara-style volatility scaling applied to weekly crypto momentum lifts average weekly returns 3.18% → 3.47% and annualized Sharpe 1.12 → 1.42; unlike equities, the improvement comes from **augmented returns** rather than crash truncation.
**Verdict: DIRECT.** Vol-scaled weekly momentum is implementable from daily candles alone; the reported margins comfortably clear our cost stack at weekly turnover.

**Revisiting Trend-following and Mean-Reversion Strategies in Bitcoin** — Soňa Beluská, Radovan Vojtko (Quantpedia). SSRN WP 4955617, 2024.
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4955617) · [Write-up](https://quantpedia.com/revisiting-trend-following-and-mean-reversion-strategies-in-bitcoin/)
Out-of-sample re-test (Nov 2015–Aug 2024) of simple rules: buy at N-day highs (MAX/trend) vs buy at N-day lows (MIN/reversion). **MAX at 10-day lookback stays alive out-of-sample including the 2022 bear; MIN underperforms in the bear**; combined MIN+MAX beats buy-and-hold on drawdown-adjusted terms; claimed daily seasonality did not replicate.
**Verdict: DIRECT.** A 10-day-high breakout long filter on BTC/ETH is nearly free to implement and its out-of-sample behavior is documented by a third party with no model risk.

**The Trend is Your Friend: Managing Bitcoin's Volatility with Momentum Signals** — Grayscale Research (practitioner), 2023.
[Report](https://research.grayscale.com/reports/the-trend-is-your-friend-managing-bitcoins-volatility-with-momentum-signals)
Practitioner demonstration that simple price-momentum overlays (moving-average based de-risking) materially cut Bitcoin drawdowns at modest return cost.
**Verdict: DIRECT.** Same recipe as the academic TSM work, packaged as a drawdown-reduction tool — which is the binding objective under prop-firm rules.

**Cryptocurrency Insights: The Impact of Volatility Targeting** — Bloomberg Professional whitepaper (practitioner), 2021.
[PDF](https://assets.bbhub.io/professional/sites/10/Crypto-Insights-The-Impact-of-Volatility-Targeting.pdf)
Shows constant-vol-target sizing of BTC/ETH smooths the return path and improves risk-adjusted performance versus constant notional, using only realized-vol estimates.
**Verdict: DIRECT.** Vol targeting is the natural translator between "signal strength" and "position size that cannot breach a 3% daily loss limit."

---

## 3. Funding rates, basis, OI, liquidations — as signals

**Crypto Carry** — Maik Schmeling, Andreas Schrimpf, Karamfil Todorov. *BIS Working Papers No. 1087*, April 2023.
[BIS page](https://www.bis.org/publ/work1087.htm) · [PDF](https://www.bis.org/publ/work1087.pdf)
Definitive treatment of perp basis/funding: carry reaches >40% p.a. and varies strongly over time; carry compresses/expands with speculative positioning; and — the part usable here — **a 10% rise in standardized carry predicts short-futures liquidations rising by ~22% of open interest over the next month**. High carry = crowded leverage = crash-risk signal.
**Verdict: FEATURE.** Carry *harvesting* is dead on this platform (house swap replaces funding), but standardized funding/basis as a **positioning/crash-risk regime input** uses exactly the funding and OI series we get for free.

**Fundamentals of Perpetual Futures** — Songrun He, Asaf Manela, Omri Ross, Victor von Wachter. arXiv 2212.06888, 2022 (rev. 2024).
[arXiv](https://arxiv.org/abs/2212.06888) · [SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4301150)
Derives no-arbitrage perp prices and cost bounds; empirically, crypto perp deviations from theoretical price are large, **correlated across coins**, and declining over time; an implied arb strategy historically earned high Sharpe.
**Verdict: FEATURE.** The theoretical map from funding to mispricing justifies using the *common component* of funding deviations across coins as a market-wide stress/dislocation factor; the arb itself needs real funding P&L we don't receive.

**Funding Rate Mechanism in Perpetual Futures** — Tianyang Zhang. SSRN WP 6185958, 2026.
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=6185958)
Models funding as an algorithmic feedback rule: a linear funding rule induces an **endogenously mean-reverting basis** in equilibrium between risk-constrained arbitrageurs and momentum speculators.
**Verdict: FEATURE.** Gives the structural reason to trade *against* extreme funding/basis readings (they mean-revert by construction) — a contrarian entry-timing input from data we already have.

**Predictability of Funding Rates** — Emre Inan. SSRN WP 5576424, 2025/2026.
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=5576424)
Out-of-sample study of BTC perp funding: double-autoregressive (DAR) models beat the no-change benchmark — funding itself is a persistent, forecastable series.
**Verdict: FEATURE.** Forecastable funding means funding *innovations* (surprises vs the AR forecast) are cleaner positioning shocks than raw levels; irrelevant for P&L here but a better-conditioned feature.

**Where does the criticality live? Early-warning signals are event-heterogeneous across seven crypto-perpetual liquidation cascades** — Ramon Marc Garcia Seuma. arXiv 2607.27070, 2026. **[NEGATIVE RESULT]**
[arXiv](https://arxiv.org/abs/2607.27070)
Tests critical-slowing-down early-warning indicators across seven BTC liquidation cascades (2022–2025, incl. the record $19B event of 2025-10-10). **No variable is event-invariant**: price carries the signature in 5/7 events but is silent in the two news-shock (tariff) cascades. The one regularity across all events: **compression of taker order-flow variance** pre-cascade — but only as a population-level precursor, not a per-event alarm.
**Verdict: FEATURE (defensive only).** Don't build a cascade *predictor*; do build a de-risking trigger: shrink size when taker-flow variance compresses while OI and funding are stretched — all computable from our tape/OI/funding feeds at 1m+ aggregation.

**Measuring the engine of a liquidation cascade: subcritical branching inside a first-order transition** — Ramon Marc Garcia Seuma. arXiv 2608.03616, 2026.
[arXiv](https://arxiv.org/abs/2608.03616)
Companion paper: measured branching ratio of the Oct-2025 crash is deeply subcritical (λ ≈ 0.1–0.2) — cascades are driven by shock × pathway timing × **liquidity withdrawal**, not a diverging self-exciting multiplier.
**Verdict: METHOD.** Mechanistic insight: during stress the danger is depth evaporation, which on this platform shows up in L2 snapshots and matters for limit-order fill realism, not in the fixed market-order slippage tier.

**Designing funding rates for perpetual futures in cryptocurrency markets** — Jaehyun Kim, Hyungbin Park. arXiv 2506.08573, 2025.
[arXiv](https://arxiv.org/abs/2506.08573)
BSDE framework for funding-rate design that keeps perp price aligned with target; includes replicating-portfolio construction for issuers.
**Verdict: METHOD.** Background theory for how funding anchors perps to spot; nothing directly tradable here.

---

## 4. Mean reversion, stat-arb, pairs and cointegration

**Statistical Arbitrage in Cryptocurrency Markets** — Thomas G. Fischer, Christopher Krauss, Alexander Deinert. *J. Risk and Financial Management* 12(1), 2019. *(pre-2020 anchor)*
[Journal (open)](https://www.mdpi.com/1911-8074/12/1/31)
Random forest on lagged returns of 40 coins predicts 120-minute cross-sectional outperformance; long top-3/short bottom-3 earned **7.1 bps/day after 15 bps half-turn costs** over a 3-month 2018 out-of-sample window.
**Verdict: DIRECT.** The template maps unusually well here: our half-turn cost (~4–5 bps incl. slippage) is *lower* than their assumed 15 bps, the 2-hour horizon respects the HFT ban and order cap, and the swap cost at 2h holding is negligible; main risk is that the 2018 edge has decayed — revalidate walk-forward.

**Copula-based trading of cointegrated cryptocurrency pairs** — Masood Tadi, Jiří Witzany. *Financial Innovation* 11, 2025 (arXiv 2023).
[Journal (open)](https://jfin-swufe.springeropen.com/articles/10.1186/s40854-024-00702-7) · [arXiv](https://arxiv.org/abs/2305.06961)
Pairs selection via linear + nonlinear cointegration tests, then copula-based mispricing index for entries on cointegrated crypto pairs; beats plain cointegration and copula baselines with net returns up to ~206% and Sharpe up to ~3.77 in backtest.
**Verdict: DIRECT (with haircuts).** Pairs entries/exits are naturally limit-order-friendly (fills against displayed depth) and market-neutral P&L is kind to the daily-loss limit; but a pair pays 4 × 3 bps in fees per round trip plus 6 bps/day combined swap, so only spreads with multi-hour-to-multi-day half-lives and wide entry thresholds survive — re-run their thresholds under our cost stack.

**Short-horizon mean reversion in cryptocurrency markets: a matched cross-market measurement** — Nadav A. Kitron, Jonathan M. Wengrowicz. arXiv 2608.21888, 2026. **[NEGATIVE RESULT]**
[arXiv](https://arxiv.org/abs/2608.21888)
At 15-minute candles, **90% of 183 Binance pairs show significant directional reversal** (vs 2.7% of US equities); effect concentrates after aggressive flow. But gross capture peaks at **~1.3 bps/trade — below realistic costs**; authors attribute it to compensated liquidity provision, not exploitable inefficiency.
**Verdict: DEAD (as a standalone), FEATURE (as timing).** 1.3 bps gross cannot clear our ~8–10 bps round trip. Its value: last-15m direction is a real, sign-stable micro-headwind/tailwind — use it to time entries of *other* signals (enter after adverse flow, not with it).

**Intraday return predictability in the cryptocurrency markets: Momentum, reversal, or both** — Zhuzhu Wen, Elie Bouri, Yahua Xu, Yang Zhao. *North American J. of Economics and Finance* 62, 2022.
[Journal](https://www.sciencedirect.com/science/article/abs/pii/S1062940822000833) · [SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4080253)
BTC 2013–2020 high-frequency evidence that intraday momentum and reversal **coexist**, with the balance flipping based on horizon, jumps, FOMC releases, and liquidity; replicated in ETH/LTC/XRP.
**Verdict: FEATURE.** Directly cautions against a single always-on intraday rule; conditions (jump flag, macro-release calendar, liquidity state) should switch between momentum and reversion modes — all computable from our candles + tape.

---

## 5. Intraday seasonality and calendar effects

**The crypto world trades at tea time: intraday evidence from centralized exchanges across the globe** — Alexander Brauneis, Roland Mestel, Erik Theissen. *Review of Quantitative Finance and Accounting* 64, 2025.
[Journal](https://link.springer.com/article/10.1007/s11156-024-01304-1) · [SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4347853)
1,940 pairs, 38 exchanges, five continents: activity, volatility, and **illiquidity all peak 16:00–17:00 UTC**; the intraday pattern is strikingly common across venues and pairs and only partly explained by venue location.
**Verdict: DIRECT.** A time-of-day volatility/liquidity schedule (quiet Asia lull, ramp into US afternoon) should scale position sizes and set which hours intraday strategies are allowed to trade; pure clock logic, zero extra data.

**Macroeconomic news and intraday seasonal volatility in the cryptocurrency markets** — Walid Ben Omrane, Fatma Houidi, Tanseli Savaser. *Applied Economics* 56(38), 2024.
[Journal](https://www.tandfonline.com/doi/abs/10.1080/00036846.2023.2212970)
BTC/ETH intraday seasonal volatility differs by day of week; **US monetary-policy news and macro surprises generate the largest seasonal-volatility effects** (ETH more macro-sensitive than BTC).
**Verdict: DIRECT.** Justifies a macro-calendar risk filter (flatten or shrink around FOMC/CPI/NFP) — crucial when one bad 30-minute window can spend the entire 3% daily loss budget.

**Impact of US Bitcoin ETF Introduction on BTC and ETH Intraday Regime Seasonality** — P. Espel et al. *Proceedings of the Future Technologies Conference (FTC) 2024*, Springer LNNS.
[Chapter](https://link.springer.com/chapter/10.1007/978-3-031-73122-8_3)
Event study around the Jan-2024 spot-ETF launch: intraday seasonalities and cross-crypto commonalities in volatility/volume strengthened on weekdays, consistent with ETF NAV/creation-redemption conventions imprinting TradFi hours onto crypto.
**Verdict: FEATURE.** Confirms pre-2024 seasonality estimates are stale: fit time-of-day/day-of-week profiles on post-2024 data only, and expect structure around US equity open/close.

**Overnight Seasonality in Bitcoin** — Quantpedia strategy write-up (practitioner), based on Padyšák & Vojtko's hourly-data work.
[Quantpedia](https://quantpedia.com/strategies/intraday-seasonality-in-bitcoin)
Documents a recurring time-of-day return pattern in BTC (concentration of returns in specific UTC hours/"overnight" windows) tradable with one entry/exit per day; related Quantpedia work (see Section 2, Beluská & Vojtko) found *daily* (day-of-week) seasonality did **not** replicate.
**Verdict: DIRECT (test first).** One-trade-a-day seasonality costs 6–8 bps round trip against hourly-scale effects of similar magnitude — it must be revalidated post-ETF on our own data before allocation; the infrastructure is trivial.

**Share of Bitcoin Volume During US Market Hours Surges to Record** — Bloomberg News, May 2024 (practitioner evidence); with **Coinbase Institutional: Trading Activity from a US Lens**.
[Bloomberg](https://www.bloomberg.com/news/articles/2024-05-21/share-of-bitcoin-volume-during-us-market-hours-surges-to-record) · [Coinbase](https://www.coinbase.com/institutional/research-insights/research/market-intelligence/trading-activity-from-a-us-lens)
Post-ETF, US-hours share of BTC volume hit records (~46% of cumulative volume through April 2024; US-hours volume ≈ 3× other sessions), tied to ETF NAV windows.
**Verdict: FEATURE.** Corroborates concentrating intraday strategies (and slippage-sensitive execution) in the US session, where displayed depth for limit fills is deepest.

---

## 6. Volatility forecasting

**Forecasting cryptocurrency volatility** — Leopoldo Catania, Stefano Grassi. *International Journal of Forecasting* 38(3), 2022.
[Journal](https://www.sciencedirect.com/science/article/abs/pii/S0169207021001059)
Crypto vol has long memory, asymmetry, time-varying skewness/kurtosis; standard GARCH performs poorly while **score-driven models with heavy tails forecast markedly better**.
**Verdict: DIRECT.** The vol input for sizing should be a heavy-tailed, long-memory estimator — not textbook GARCH(1,1); fit daily, apply hourly.

**Forecasting volatility of Bitcoin** — Lykke Ø. Bergsli, Andrea F. Lind, Peter Molnár, Michał Polasik. *Research in International Business and Finance* 59, 2022.
[Journal](https://www.sciencedirect.com/science/article/pii/S0275531921001616)
Horse race of GARCH family (EGARCH, GJR, IGARCH, MSGARCH, APARCH) vs HAR-RV: **HAR models using intraday realized volatility beat GARCH for short-horizon forecasts**; EGARCH best within GARCH family.
**Verdict: DIRECT.** We have 1s–1m candles, so realized-vol HAR is the natural default: cheap, robust, and empirically the winner at the daily horizon that drives vol targeting.

**Crypto Volatility Forecasting: Mounting a HAR, Sentiment, and Machine Learning Horserace** — Alexander Brauneis, Mehmet Sahiner. *Asia-Pacific Financial Markets* 33(1), 2026.
[Journal](https://link.springer.com/article/10.1007/s10690-024-09510-6) · [Open PDF](https://discovery.dundee.ac.uk/ws/portalfiles/portal/143001999/s10690-024-09510-6.pdf)
HAR vs five ML methods with AI-generated news sentiment: ML (LightGBM/XGBoost/LSTM) modestly improves on HAR; **sentiment does not help HAR** and helps ML only nonlinearly (improves ~54% of cases).
**Verdict: METHOD.** Honest benchmark: expect single-digit-% accuracy gains from ML vol models over HAR — take the gain if the pipeline exists, but HAR alone is not leaving much on the table; sentiment data isn't in our feed anyway.

---

## 7. ML for price prediction and regime detection

**Machine Learning-Based Bitcoin Trading Under Transaction Costs: Evidence From Walk-Forward Forecasting** — Andrei Bysik, Robert Ślepaczuk. arXiv 2606.00060, 2026.
[arXiv](https://arxiv.org/abs/2606.00060)
27-fold walk-forward on ~70k hourly BTC bars (2018–2026), XGBoost vs LSTM vs iTransformer. **Naive sign-trading dies at 10 bps costs**; a cost-aware execution filter (trade only when |forecast| exceeds a cost threshold) restores profitability; best long-only XGBoost: >65% annualized, Sharpe > 1 after costs. XGBoost ≥ neural nets, without formal statistical dominance.
**Verdict: DIRECT.** The single most on-point ML study for this platform: hourly horizon, honest costs at our cost scale, walk-forward protocol, and the transferable lesson that **the edge is in the trade filter, not the forecaster**.

**Machine learning for cryptocurrency market prediction and trading** — Patrick Jaquart, Sven Köpke, Christof Weinhardt. *Journal of Finance and Data Science* 8, 2022.
[Journal (open)](https://www.sciencedirect.com/science/article/pii/S2405918822000174)
Daily relative-movement classification on the top-100 coins: accuracies 52.9–54.1% (57.5–59.5% on high-confidence subset); LSTM/GRU-ensemble long-short earns **after-cost annualized Sharpe ≈ 3.2** vs 1.33 buy-and-hold.
**Verdict: DIRECT (with skepticism).** Daily-horizon cross-sectional ML long-short is exactly our shape (hundreds of perps, daily candles); haircut expectations for the flat swap on both legs and re-test with CPCV — the reported Sharpe predates 2022–2024 regime shifts.

**Forecasting and trading cryptocurrencies with machine learning under changing market conditions** — Helder Sebastião, Pedro Godinho. *Financial Innovation* 7(3), 2021. **[MIXED/NEGATIVE RESULT]**
[Journal (open)](https://jfin-swufe.springeropen.com/articles/10.1186/s40854-020-00217-x)
BTC/ETH/LTC with linear models, random forests, SVMs, validated in turmoil and tested in a bear market: predictability is fragile when the regime flips between validation and test; only ensemble/consensus strategies stayed usable, with thin margins after costs.
**Verdict: METHOD.** The canonical caution that crypto ML edges are regime-dependent: require every model to survive a validation→test regime flip before funding it.

**A Comprehensive Analysis of Machine Learning Models for Algorithmic Trading of Bitcoin** — Abdul Jabbar, Syed Qaisar Jalil. arXiv 2407.18334, 2024.
[arXiv](https://arxiv.org/abs/2407.18334)
41 models (21 classifiers, 20 regressors) benchmarked in backtest, forward test, and live-style runs; Random Forest and SGD-based models lead on profit/risk. Does **not** rigorously settle after-cost profitability.
**Verdict: METHOD.** Useful model-family ranking (trees ≥ deep nets on tabular crypto features, again); its silence on costs means no strategy conclusions transfer.

**Exploring the predictability of cryptocurrencies via Bayesian hidden Markov models** — Constandina Koki, Stefanos Leonardos, Georgios Piliouras. *Research in International Business and Finance* 59, 2022.
[Journal](https://www.sciencedirect.com/science/article/abs/pii/S0275531921001756) · [arXiv](https://arxiv.org/abs/2011.03741)
Non-homogeneous 4-state HMMs on BTC/ETH/XRP beat competing specifications one-step-ahead; states map to bull/bear/calm regimes; best exogenous predictors: own momentum, VIX, US Treasury yield.
**Verdict: DIRECT.** A 3–4 state HMM on daily returns+vol is a cheap regime gate for switching between trend and mean-reversion modules and for scaling gross exposure; fits our data and horizons exactly.

---

## 8. Order-flow imbalance and trade-tape features (1m+ aggregation)

**Order flow analysis of cryptocurrency markets** — Eduard Silantyev. *Digital Finance* 1, 2019. *(pre-2020 anchor)*
[Journal (open PDF)](https://link.springer.com/content/pdf/10.1007/s42521-019-00007-w.pdf)
BitMEX XBTUSD trade/quote study: **trade-flow imbalance explains contemporaneous price change better than book (order) flow imbalance**, and the OFI→return relation is strongly linear at coarser intervals.
**Verdict: FEATURE.** Sets the feature choice: on our feed, tape-derived signed-volume imbalance at 1m+ bars is the right primitive (and L2-snapshot OFI second), staying safely above the banned sub-second regime.

**Cross-Impact of Order Flow Imbalance in Equity Markets** — Rama Cont, Mihai Cucuringu, Chao Zhang. *Quantitative Finance* 23(10), 2023.
[arXiv](https://arxiv.org/abs/2112.13213) · [Journal](https://www.tandfonline.com/doi/abs/10.1080/14697688.2023.2236159)
Multi-level "integrated OFI" (aggregating top book levels via PCA) explains contemporaneous impact better than best-level OFI; cross-asset OFI adds nothing contemporaneously, but **lagged cross-asset OFIs do forecast future returns at short horizons** (decaying fast).
**Verdict: FEATURE.** Equities methodology that ports to our L2 snapshots: integrated OFI per coin at 1m bars, plus lagged BTC/ETH OFI as features for alt perps (crypto's lead-lag structure is strong).

**Order Flow and Cryptocurrency Returns** — Alexia Anastasopoulos, Nikola Gradojevic, Fred Liu, Alex Maynard, Ilias Tsiakas. *Journal of Financial Markets*, 2026 (SSRN 2024).
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=5020002) · [Journal](https://www.sciencedirect.com/science/article/pii/S1386418126000029)
Aggregate ("world") order flow across venues has substantial explanatory and predictive power for the cross-section of crypto returns: 1σ of world order flow ≈ **+1.9% daily / +2.9% weekly** returns.
**Verdict: FEATURE.** Strong support for daily-aggregated signed tape volume as a cross-sectional return predictor — our tape covers Binance/Bybit/Hyperliquid, a decent proxy for "world" flow at the coins we trade.

**Nowcasting bitcoin's crash risk with order imbalance** — Dimitrios Koutmos, Wang Chun Wei. *Review of Quantitative Finance and Accounting* 61, 2023.
[Journal](https://link.springer.com/article/10.1007/s11156-023-01148-1) · [Open access](https://pmc.ncbi.nlm.nih.gov/articles/PMC10040314/)
GEV/logistic models: order imbalance (with blockchain/network controls) nowcasts BTC crash episodes; imbalance stays significant up to a 7-day lag.
**Verdict: FEATURE.** Order-imbalance-based crash nowcasting is a natural input to the daily-loss-limit guardian: cut gross when imbalance turns persistently sell-heavy.

**Explainable Patterns in Cryptocurrency Microstructure** — Bartosz Bieganowski, Robert Ślepaczuk. arXiv 2602.00776, 2026.
[arXiv](https://arxiv.org/abs/2602.00776)
Binance perp futures, 1-second data, 2022–2025, five assets across the cap spectrum: stable **cross-asset** microstructure patterns (OFI, spread, adverse-selection metrics) for short-horizon returns; backtested as taker and fixed-depth maker strategies; flash-crash case study validates classic microstructure theory.
**Verdict: FEATURE.** Evidence the OFI→return mapping is *portable across coins* — you can pool training data across the universe instead of fitting per-coin models; use only its ≥1s (ideally ≥1m) aggregations.

**Order-Flow Imbalance and Short-Horizon Return Predictability in Cryptocurrency Markets** — Rem Vafin. SSRN WP 6938742, 2026.
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=6938742)
Survey/framework paper: precise OFI definitions for crypto (where aggressor side is *reported*, not inferred), a reproducible evaluation protocol with out-of-sample tests, realistic costs, and data-snooping control.
**Verdict: METHOD.** Use its measurement definitions and evaluation checklist when building the OFI feature pipeline.

---

## 9. Drawdown-constrained portfolio construction and challenge math

**Optimal Investment Strategies for Controlling Drawdowns** — Sanford Grossman, Zhongquan Zhou. *Mathematical Finance* 3(3), 1993. *(pre-2020 anchor)*
[Semantic Scholar](https://www.semanticscholar.org/paper/OPTIMAL-INVESTMENT-STRATEGIES-FOR-CONTROLLING-Grossman-Zhou/386324a45f74173fc68cffcc20b99baefdf02269)
Founding result: maximize growth subject to wealth ≥ α × running maximum; optimal policy scales risk in proportion to the **distance to the drawdown floor** (TIPP/CPPI-style cushion rule).
**Verdict: DIRECT.** The static max-DD rule (3–6% below starting balance) is literally a Grossman–Zhou floor: bet size should be proportional to remaining cushion, going to ~0 at the barrier.

**Risk-Constrained Kelly Gambling** — Enzo Busseti, Ernest K. Ryu, Stephen Boyd. *Journal of Investing*, 2016.
[PDF](https://stanford.edu/~boyd//papers/pdf/kelly.pdf) · [arXiv](https://arxiv.org/abs/1603.06183)
Adds to Kelly the constraint **P(wealth drops below α) ≤ β**, derives a convex (tractable) surrogate via a drawdown-risk bound, giving "light" risk-constrained Kelly weights.
**Verdict: DIRECT.** This is *the* sizing formalism for the challenge: set α = static DD barrier, β = acceptable bust probability, and solve for per-trade fractions; only needs our own trade-outcome distribution estimates.

**Multi-Period Portfolio Selection with Drawdown Control** — Peter Nystrup, Stephen Boyd, Erik Lindström, Henrik Madsen. *Annals of Operations Research* 282, 2019.
[PDF](https://web.stanford.edu/~boyd/papers/pdf/multiperiod_portfolio_drawdown.pdf)
Model-predictive-control formulation trading off return, risk, transaction costs, and an explicit drawdown constraint across periods; practical, convex, and regime-aware (pairs naturally with HMM state estimates).
**Verdict: DIRECT.** The multi-day version of the sizing problem — how much risk to spend today given remaining DD budget and profit target — in an implementable convex program.

**On Drawdown-Modulated Feedback Control in Stock Trading** — Chung-Han Hsieh, B. Ross Barmish. arXiv 1710.01503, 2017.
[arXiv](https://arxiv.org/abs/1710.01503)
Feedback-control result: investment modulated linearly by distance-to-max-drawdown guarantees the drawdown constraint is **never** violated, for any price path — a robust (distribution-free) guarantee, unlike probabilistic Kelly bounds.
**Verdict: DIRECT.** The hard static-DD rule wants a hard guarantee: their gain-modulation rule is a few lines of code on top of any signal engine and makes barrier breach structurally impossible (up to gap risk).

**Prop-firm challenge probability math — grey literature.** No peer-reviewed/SSRN treatment of prop-firm challenge optimization was found in this sweep (searched SSRN/arXiv variants; nothing verifiable surfaced — a genuine gap and possibly an edge to derive in-house). The best formalized practitioner treatments located:
[Copilink: Prop Firm Challenge Survival Calculator / Probability Math Guide](https://copilink.com/articles/prop-firm-challenge-survival-calculator-probability-math) · [OneTradeJournal: Pass-Probability Calculator](https://onetradejournal.com/tools/prop-firm-challenge-calculator)
Both implement random-walk pass-probability calculators over (win rate, R:R, risk/trade, target, daily/max DD, trade count) and reach the right qualitative result: **pass probability is single-peaked in risk per trade** — too small never reaches target, too big hits the barrier.
**Verdict: DIRECT (rebuild internally).** Treat the challenge as first-passage of a drifted process between an absorbing lower barrier (max/daily DD) and upper target (9–12%); derive optimal risk fraction from our own strategy's estimated edge/variance rather than trusting web calculators. The daily-reset 3% limit makes it a nested barrier problem — worth an in-house note; the academic barrier-control papers above supply the machinery.

---

## 10. Walk-forward validation and backtest overfitting

**The Probability of Backtest Overfitting** — David H. Bailey, Jonathan Borwein, Marcos López de Prado, Qiji Jim Zhu. *Journal of Computational Finance*, 2015 (SSRN 2013). *(anchor)*
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=2326253)
Defines PBO and the CSCV (combinatorially symmetric cross-validation) estimator: the probability that the best in-sample configuration underperforms the median out-of-sample. The foundational multiple-testing correction for strategy selection.
**Verdict: DIRECT.** Compute PBO over every hyperparameter sweep before promoting a config; especially binding for us because the walk-forward data window per coin/regime is small.

**The Deflated Sharpe Ratio: Correcting for Selection Bias, Backtest Overfitting and Non-Normality** — David H. Bailey, Marcos López de Prado. *Journal of Portfolio Management*, 2014. *(anchor)*
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=2460551)
DSR adjusts an observed Sharpe for the number of trials, sample length, skew, and kurtosis — a p-value for "is this Sharpe real given how many things I tried."
**Verdict: DIRECT.** The promotion gate: a strategy ships only if DSR > 0.95 given the true trial count of the research loop.

**Backtest Overfitting in the Machine Learning Era: A Comparison of Out-of-Sample Testing Methods in a Synthetic Controlled Environment** — Hamid R. Arian, Daniel Norouzi M., Luis A. Seco. *Knowledge-Based Systems* 305, 2024.
[SSRN](https://papers.ssrn.com/sol3/papers.cfm?abstract_id=4778909) · [Journal](https://www.sciencedirect.com/science/article/abs/pii/S0950705124011110)
In a synthetic environment with known ground truth, **CPCV (combinatorial purged CV) clearly beats K-fold, purged K-fold, and walk-forward** on PBO and DSR test statistics; plain **walk-forward is notably weak at preventing false discoveries** (high temporal variability, weak stationarity); proposes Bagged/Adaptive CPCV variants.
**Verdict: DIRECT.** The post-2020 refinement the brief asked for: use CPCV for model *selection* and reserve a final untouched walk-forward segment for *confirmation* — not walk-forward alone.

**Spurious Predictability in Financial Machine Learning** — Sotirios D. Nikolopoulos. arXiv 2604.15531, 2026.
[arXiv](https://arxiv.org/abs/2604.15531)
"Falsification audit": run the entire research workflow on synthetic null (zero-predictability) markets; any workflow that finds significance there is flagged spurious; also measures the in-sample→walk-forward performance-inflation gap. Case studies suggest many published financial-ML findings are methodological artifacts.
**Verdict: DIRECT.** Cheap and powerful for a small team: before trusting any pipeline, feed it permuted/simulated null data — if it still "finds alpha," the pipeline is broken.

**Interpretable Hypothesis-Driven Trading: A Rigorous Walk-Forward Validation Framework for Market Microstructure Signals** — Gagan Deep, Akash Deep, William Lamptey. arXiv 2512.12924, 2025. **[SOBERING RESULT]**
[arXiv](https://arxiv.org/abs/2512.12924)
34-period rolling walk-forward on five microstructure patterns across 100 equities: honest validation yields **0.55% annualized, Sharpe 0.33** — but max DD −2.76% and beta ≈ 0.06. A template for what rigorously validated microstructure alpha actually looks like: small, but with exactly the drawdown profile a prop challenge wants.
**Verdict: METHOD.** Calibrates expectations and offers a validation template; also a hint that low-Sharpe/low-DD signals, stacked, suit a DD-constrained mandate better than one high-Sharpe/fat-tailed signal.

---

## Top 10 actionable items (ranked)

1. **Volatility-targeted sizing on a HAR-RV forecast** (Moreira-Muir; Bergsli et al.; Catania-Grassi). Size every position as `target_vol / forecast_vol`, with a heavy-tailed HAR fit on realized vol from 1m candles. *Data:* 1m–1d OHLCV. *Effort:* Low. This is simultaneously the best-documented Sharpe improver and the mechanism that keeps daily P&L variance inside the 3% loss limit.

2. **Drawdown-cushion position modulation + risk-constrained Kelly calibration** (Grossman-Zhou; Hsieh-Barmish; Busseti-Ryu-Boyd; in-house first-passage note for the nested daily/static barriers and 9–12% target). *Data:* own equity curve + strategy outcome distribution. *Effort:* Low–medium (pure math/code, no market data). Highest ratio of pass-probability improvement to effort; no verified academic prop-firm treatment exists, so deriving it is also a small edge.

3. **Daily/weekly time-series momentum (trend) on BTC, ETH, and top-OI perps, vol-scaled** (Liu-Tsyvinski RFS; Han-Kang-Ryu — TSM is what survives realistic costs; Beluská-Vojtko 10-day-high rule; Grayscale). *Data:* daily candles. *Effort:* Low–medium. Add the index/gold/CL perps — their swap is cheaper (0.5 bps) and TSM is the most cross-asset-portable signal in existence.

4. **CTREND-style cross-sectional trend/momentum long-short over large-cap perps, weekly rebalance** (Fieberg et al. JFQA — survives costs in big liquid coins; Han-Kang-Ryu constraints: big caps only, cap per-coin weight per Grobys tail warning). *Data:* daily OHLCV + volume across the universe; OI to define the tradable large-cap set. *Effort:* Medium–high (universe plumbing, 28 indicators, weekly pipeline).

5. **CPCV + DSR/PBO + null-data falsification as the research loop's promotion gate** (Arian-Norouzi-Seco; Bailey-LdP ×2; Nikolopoulos). *Data:* none beyond backtests. *Effort:* Medium once; amortizes forever. Nothing above ships without passing this — on a 3–6% max-DD account, a false discovery is an account loss.

6. **Time-of-day / macro-calendar risk scheduling** (Brauneis-Mestel-Theissen tea-time; Ben Omrane et al.; Espel post-ETF; Bloomberg/Coinbase US-hours evidence). Scale gross by the hour-of-day vol/liquidity profile (fit post-2024 only), flatten into FOMC/CPI windows, concentrate intraday trading in 13:00–21:00 UTC. *Data:* clock + candles + a free macro calendar. *Effort:* Low.

7. **Tape order-flow imbalance at 1m–1d aggregation as a directional feature set** (Silantyev — trade flow > book flow; Anastasopoulos et al. — daily/weekly predictive power; Cont-Cucuringu-Zhang — integrated OFI + lagged BTC→alt cross-flow; Bieganowski-Ślepaczuk — pool across coins; Vafin — measurement protocol). *Data:* trades tape (aggressor side reported) + L2 snapshots. *Effort:* Medium (feature pipeline), feeds items 4 and 9.

8. **Funding + OI positioning/crowding regime filter** (BIS Crypto Carry — stretched carry predicts liquidations; Zhang — basis mean-reverts by construction; Inan — use funding surprises; Garcia Seuma — taker-flow variance compression as defensive trigger, and don't attempt per-event crash prediction). Standardize funding and ΔOI per coin; extreme crowding ⇒ cut size / lean contrarian. *Data:* funding, OI, tape. *Effort:* Low–medium. Remember: as *signal* only — carry itself is dead here.

9. **Hourly XGBoost direction model with a cost-aware trade filter** (Bysik-Ślepaczuk — the filter is the edge; Jaquart et al. — daily cross-sectional variant; Jabbar-Jalil — prefer tree ensembles; Sebastião-Godinho — demand regime-flip robustness). Only act when |forecast| > k × (6 bps + slippage + expected swap). *Data:* 1h candles + features from items 6–8. *Effort:* High. Do after items 1–6 exist.

10. **HMM regime gate (3–4 states) switching trend vs mean-reversion modules and gross exposure** (Koki-Leonardos-Piliouras; Wen et al. — momentum and reversal coexist and alternate; Nystrup et al. — MPC uses the state estimate for the DD-aware allocation). *Data:* daily returns + realized vol (optionally VIX from index perps). *Effort:* Medium.

### Explicitly dead / do-not-build on this platform
- **Funding-rate carry harvesting** (BIS Crypto Carry economics, He et al. arb): house swap replaces funding on both sides — no carry P&L exists.
- **Sub-15-minute mean-reversion market-taking** (Kitron-Wengrowicz): ~1.3 bps gross vs ~8–10 bps round-trip cost; also brushes the HFT ban.
- **Naive ML sign-trading without a cost filter** (Bysik-Ślepaczuk): dies at cost levels below ours.
- **Small-cap cross-sectional momentum at face value** (Han-Kang-Ryu): the reported spreads don't survive realistic execution outside large caps.
- **Anything predicated on maker rebates or fee tiers**: maker == taker here, so pure liquidity-provision economics (e.g., the maker legs in Bieganowski-Ślepaczuk) don't transfer.

### Surprising findings worth remembering
- Walk-forward — the industry default — is one of the *weakest* overfitting defenses in controlled comparison (Arian et al.); CPCV should select, walk-forward only confirm.
- Crypto momentum's variance is literally undefined (power-law α < 3, Grobys et al.) — position caps are not optional.
- The one cross-event liquidation-cascade precursor is a *compression* (not expansion) of taker order-flow variance (Garcia Seuma).
- Post-ETF, crypto has partially adopted TradFi's clock (Espel; Bloomberg) — pre-2024 seasonality estimates are stale.
- No academic literature on prop-firm challenge optimization exists yet — the barrier-control papers (Sec. 9) contain everything needed to derive it.
