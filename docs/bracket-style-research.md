# Small-target / high-winrate style: literature vs our A/B

2026-09-13. Agent sweep (30+ sources, evidence-graded) + in-house evalsim
A/B on Select geometry. Remarkable convergence.

## Theory that explains our A/B results
- First-passage identity: P(win) = SL/(TP+SL) on noise — win rate is a
  GEOMETRY CHOICE, zero expectancy minus costs for every bracket. 8bps
  costs on a 1:1 0.5% bracket → breakeven hit rate 58%. This is why
  -take-profit 0.006 collapsed to 1% pass: capping wins at 0.6% vs 2.25%
  stops inverted the barrier asymmetry (needs ~15 clean wins to target).
- Dubins-Savage: timid play (grind) optimal ONLY for superfair games;
  bold play optimal for subfair. Eval = race to +9% before −3%; population
  passes ~14% (FPFX 300k accounts) ≈ no-edge first-passage rate.
- Browne 1999: deadline pressure → raise variance. MFP evals have NO
  deadline (30d inactivity only) → not applicable, stay the course.
- Kaminski-Lo: stops cut expectancy under random walk/drift; help only
  under momentum. Breakeven stops = variance tool, not expectancy tool →
  helps BARRIER objectives (evals: our +3pp pass), hurts EXPECTANCY
  objectives → FUNDED PRESET: no BE lock (or arm ≥1R), keep trend ratchet.
- Odean/Barber: <1% of day traders net-profitable over 15y; mechanical
  stops remove the expensive half of disposition (letting losers run);
  small-TP keeps the cheap half (foregone right tail).
- de Finetti dividend barrier: pay out everything above a fixed reserve =
  optimal for expected extracted cash when the account is a limited-
  liability option — exactly our funded reserve-drain policy.
- Gold macro playbook (for future FX system): reaction swift (first
  minutes), asymmetric (misses > beats), tradeable minutes-to-4h, enter
  post-spike consolidation, never at the print (spreads fiction). Crypto:
  BTC ignores surprise SIGN (NY Fed) — trade vol not direction (= our
  calendar flatten).

## What we adopted vs shelved (empirics agreed with theory)
- ADOPTED: breakeven lock 0.5%→0.3% of start (evals only): 31%/139.6 py
  vs 28%/131.3. Plateau-robust. Literature caveat honored: funded preset
  omits it.
- SHELVED (built, default off): TakeProfitFrac (1-4% pass in evals),
  TradeRiskFrac 0.5% (12%). May suit income-objective contexts (real FX
  later), never barrier races.
- Funded preset addition to test: self-imposed daily loss cap ~1-1.2%
  (blocks Coval-Shumway loss-escalation; firm's 3% is the outer wall).
