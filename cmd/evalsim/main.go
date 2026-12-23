package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/risk"
	"perpquant/internal/rotation"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
	"perpquant/internal/store"
	"perpquant/internal/validate"
	"perpquant/internal/vol"
)

// evalsim replays history as consecutive evaluation attempts: fresh account
// each attempt, shared warm signal state, full stop-stack emulation — the
// empirically-grounded version of the lifecycle Monte Carlo. Optionally adds
// the weekend alt rotation sleeve alongside the primary trend market.
func main() {
	dataDir := flag.String("data", "data", "journal root")
	coin := flag.String("coin", "BTCUSDT", "primary trend market symbol")
	interval := flag.String("interval", "1h", "candle interval")
	balance := flag.Float64("balance", 100000, "account size")
	target := flag.Float64("target", 8, "profit target pct")
	dailyLoss := flag.Float64("daily-loss", 4, "daily loss pct")
	maxDD := flag.Float64("max-dd", 6, "static drawdown pct")
	maxNotional := flag.Float64("max-notional", 290000, "notional cap")
	volTarget := flag.Float64("daily-vol-target", 0.065, "primary market vol target")
	tsmN := flag.Int("tsm-n", 168, "TSM lookback")
	threshold := flag.Int("tsm-threshold", 25, "conviction deadband (hundredths)")
	profitTrigger := flag.Float64("profit-trigger", 0, "ratchet trigger fraction")
	profitTrail := flag.Float64("profit-trail", 0.015, "ratchet trail fraction")
	maxDays := flag.Int("max-days", 60, "give up an attempt after this many days")
	weekendMult := flag.Float64("weekend-mult", 1.0, "primary market size multiplier on Sat/Sun UTC")
	rotCoins := flag.String("rot-coins", "", "comma-separated alt symbols for the rotation sleeve (empty = off)")
	rotTop := flag.Int("rot-top", 2, "rotation: hold the top-N alts")
	rotLookback := flag.Int("rot-lookback", 672, "rotation: trailing-return lookback bars")
	rotVolTarget := flag.Float64("rot-vol-target", 0.04, "rotation: sleeve daily vol target (split across picks)")
	rotAlways := flag.Bool("rot-always", false, "rotation active all week (default: weekends only)")
	rotPositive := flag.Bool("rot-positive", false, "rotation: only long alts with positive trailing return")
	minStopFrac := flag.Float64("min-stop-frac", 0, "block entries whose budget stop sits closer than this fraction of price (0 = off)")
	stopVolMult := flag.Float64("stop-vol-mult", 0, "raise the stop floor to mult x hourly vol (0 = off)")
	stopCooloff := flag.Duration("stop-cooloff", 0, "block re-entry for this long after a stop-out (0 = off)")
	nullSeed := flag.Int64("null-seed", 0, "shuffle close-to-close returns with this seed: zero-skill baseline run (0 = real data)")
	funded := flag.Bool("funded", false, "funded mode: no profit target, daily payout extraction, first withdrawal locks the MLL floor to start")
	dailyTake := flag.Float64("daily-take", 0, "flatten and pause once day PnL reaches this fraction of start (0 = off)")
	payout := flag.Float64("payout", 100, "funded: gross payout extracted per day when the buffer allows")
	payoutAll := flag.Bool("payout-all", false, "funded: withdraw everything above the reserve each day (platform allows any amount >= 100 once a day)")
	reserve := flag.Float64("reserve", 300, "funded: retained profit above start required before extracting")
	netBetaCap := flag.Float64("net-beta-cap", 0, "cap on absolute net signed notional across the crypto cluster (0 = off)")
	rotRegime := flag.String("rot-regime", "off", "gate the sleeve on the primary signal: off | long (primary long only) | notflat")
	beTrigger := flag.Float64("be-trigger", 0, "breakeven lock trigger fraction (0 = off)")
	beLock := flag.Float64("be-lock", 0.003, "breakeven fixed lock fraction once armed")
	takeProfit := flag.Float64("take-profit", 0, "bank a position at this open-profit fraction (0 = off)")
	tradeRisk := flag.Float64("trade-risk", 0, "per-position stop budget cap fraction (0 = envelope share)")
	flag.Parse()

	oiByCoin := loadOI(*dataDir)

	type mkt struct {
		id        string
		symbol    string
		ens       *signal.Ensemble
		ewma      *vol.EWMA
		prevClose float64
		rot       bool
	}
	var mkts []*mkt
	byID := map[string]*mkt{}
	add := func(symbol string, ens *signal.Ensemble, rot bool) *mkt {
		m := &mkt{
			id: "binance|" + symbol, symbol: symbol, ens: ens,
			ewma: vol.NewEWMA(0.97, 86400/3600), rot: rot,
		}
		mkts = append(mkts, m)
		byID[m.id] = m
		return m
	}

	spec := signal.Spec{{Kind: "tsmb", A: *tsmN, B: *threshold, Weight: 1}}
	primaryEns, err := spec.Build()
	if err != nil {
		log.Fatal(err)
	}
	add(*coin, primaryEns, false)

	var ranker *rotation.Ranker
	if *rotCoins != "" {
		ranker = rotation.New(rotation.Config{
			LookbackBars: *rotLookback, TopN: *rotTop,
			WeekendOnly: !*rotAlways, RequirePositive: *rotPositive,
		})
		for _, sym := range strings.Split(*rotCoins, ",") {
			sym = strings.TrimSpace(sym)
			if sym == "" {
				continue
			}
			id := "binance|" + sym
			ens := &signal.Ensemble{Members: []signal.Weighted{{
				Signal: &rotation.Member{R: ranker, Market: id}, Weight: 1,
			}}}
			add(sym, ens, true)
		}
	}

	var merged []core.Candle
	primaryCount := 0
	for _, m := range mkts {
		candles, err := store.ReadCandles(*dataDir, "binance", m.symbol, *interval)
		if err != nil || len(candles) == 0 {
			log.Fatalf("candles %s: %v (%d)", m.symbol, err, len(candles))
		}
		if *nullSeed != 0 {
			h := int64(0)
			for _, ch := range m.symbol {
				h = h*31 + int64(ch)
			}
			candles = validate.NullCandles(candles, rand.New(rand.NewSource(*nullSeed*1_000_003+h)))
		}
		if m.symbol == *coin {
			primaryCount = len(candles)
		}
		merged = append(merged, candles...)
	}
	sort.SliceStable(merged, func(i, k int) bool { return merged[i].CloseTime < merged[k].CloseTime })

	feed := func(m *mkt, c core.Candle) {
		if m.prevClose > 0 && c.Close > 0 {
			m.ewma.Update(c.Close/m.prevClose - 1)
		}
		m.prevClose = c.Close
	}

	warmBars := *tsmN * 2
	if ranker != nil && *rotLookback+48 > warmBars {
		warmBars = *rotLookback + 48
	}
	warmed, warmEnd := 0, int64(0)
	i := 0
	for ; i < len(merged) && warmed < warmBars; i++ {
		c := merged[i]
		m := byID[c.Provider+"|"+c.Symbol]
		m.ens.Update(c)
		feed(m, c)
		if c.Symbol == *coin {
			warmed++
			warmEnd = c.CloseTime
		}
	}

	var schedule func(time.Time) float64
	if *weekendMult != 1.0 {
		wm := *weekendMult
		schedule = func(t time.Time) float64 {
			if wd := t.UTC().Weekday(); wd == time.Saturday || wd == time.Sunday {
				return wm
			}
			return 1
		}
	}
	always := func(time.Time) float64 { return 1 }

	type episode struct {
		outcome   string
		days      float64
		pnl       float64
		extracted float64
		payouts   int
	}
	var episodes []episode
	ctx := context.Background()
	for i < len(merged) {
		specs := map[string]execsim.MarketSpec{}
		var mcfgs []engine.MarketConfig
		for _, m := range mkts {
			oi := oiByCoin[m.symbol]
			if oi <= 0 {
				oi = 3e8
			}
			specs[m.id] = execsim.MarketSpec{Class: core.Crypto, OpenInterestUsd: oi}
			mc := engine.MarketConfig{ID: m.id, MaxNotional: *maxNotional, Ensemble: m.ens}
			if m.rot {
				mc.Schedule = always
			}
			mcfgs = append(mcfgs, mc)
		}
		acct := execsim.NewAccount(*balance, specs)
		exec := &execsim.Adapter{Acct: acct}
		env := risk.New(risk.Limits{
			StartingBalance: *balance, DailyLossPct: *dailyLoss, MaxDrawdownPct: *maxDD,
			BufferPct: 25, MaxPositionNotional: *maxNotional,
		})
		ctrl := sizing.NewController(sizing.Config{
			CushionMult: 75, VolBudgetFrac: 0.33, MaxNotional: *maxNotional, DailyVolTarget: *volTarget,
		}, env)
		for _, m := range mkts {
			if m.rot {
				ctrl.SetTarget(m.id, *rotVolTarget/float64(*rotTop))
			}
		}
		eng := engine.New(engine.Config{
			RebalanceFrac: 0.10, MinOrderNotional: 100, Schedule: schedule,
			EmulateStops: true, ProfitTriggerFrac: *profitTrigger, ProfitTrailFrac: *profitTrail,
			MinStopFrac: *minStopFrac, StopVolMult: *stopVolMult, StopCooloff: *stopCooloff,
			DailyProfitFrac:      *dailyTake,
			NetExposureCap:       *netBetaCap,
			BreakevenTriggerFrac: *beTrigger, BreakevenLockFrac: *beLock,
			TakeProfitFrac: *takeProfit, TradeRiskFrac: *tradeRisk,
		}, mcfgs, env, exec)
		eng.Sizer = ctrl
		eng.Log = log.New(io.Discard, "", 0)

		startIdx := i
		startTime := merged[i].OpenTime
		outcome := "unresolved"
		marks := map[string]float64{}
		extracted, payouts := 0.0, 0
		dayKey := ""
		for ; i < len(merged); i++ {
			c := merged[i]
			m := byID[c.Provider+"|"+c.Symbol]
			if m.ewma.Ready() {
				ctrl.SetVol(m.id, m.ewma.Daily())
			}
			if *funded {
				// payout window: at each NY-day roll, flat and buffered -> extract
				key := risk.DayKey(time.UnixMilli(c.CloseTime))
				if dayKey != "" && key != dayKey {
					flat := true
					for _, mm := range mkts {
						if s, _ := acct.PositionSize(mm.id); s != 0 {
							flat = false
							break
						}
					}
					take := *payout
					if *payoutAll {
						take = acct.Balance - *balance - *reserve
					}
					if flat && take >= 100 && acct.Balance-*balance >= *reserve+take {
						acct.Balance -= take
						extracted += take
						payouts++
						if payouts == 1 {
							env.LockMLLToStart()
						}
					}
				}
				dayKey = key
			}
			if err := eng.OnCandle(ctx, c); err != nil {
				log.Fatal(err)
			}
			if ranker != nil && *rotRegime != "off" && !m.rot {
				s := primaryEns.Score()
				ranker.SetRegimeOK((*rotRegime == "long" && s > 0) || (*rotRegime == "notflat" && s != 0))
			}
			feed(m, c)
			marks[m.id] = c.Close
			eq := acct.Equity(marks)
			if !*funded && eq >= *balance*(1+*target/100) {
				outcome = "pass"
				i++
				break
			}
			if eng.Stopped() {
				outcome = "bust"
				i++
				break
			}
			if !*funded && float64(c.CloseTime-startTime) > float64(*maxDays)*86_400_000 {
				outcome = "timeout"
				i++
				break
			}
		}
		endIdx := i - 1
		if endIdx <= startIdx {
			break
		}
		days := float64(merged[endIdx].CloseTime-startTime) / 86_400_000
		eq := acct.Equity(marks)
		episodes = append(episodes, episode{outcome: outcome, days: days, pnl: eq - *balance, extracted: extracted, payouts: payouts})
	}

	if *funded {
		totalEx, totalDays, funded1 := 0.0, 0.0, 0
		var lifes, exs []float64
		for _, ep := range episodes {
			totalEx += ep.extracted
			totalDays += ep.days
			if ep.payouts > 0 {
				funded1++
			}
			lifes = append(lifes, ep.days)
			exs = append(exs, ep.extracted)
		}
		sort.Float64s(lifes)
		sort.Float64s(exs)
		yrs := totalDays / 365
		fmt.Printf("FUNDED mode: daily-take %.1f%%, payout %.0f/day above reserve %.0f\n", *dailyTake*100, *payout, *reserve)
		fmt.Printf("accounts %d over %.1f account-years | reached first payout: %d (%.0f%%)\n",
			len(episodes), yrs, funded1, 100*float64(funded1)/float64(len(episodes)))
		fmt.Printf("median lifetime %.0f days | median extracted/account %.0f | mean extracted/account %.0f\n",
			lifes[len(lifes)/2], exs[len(exs)/2], meanF(exs))
		fmt.Printf("extraction per account-year %.0f | vs eval replacement cost ~128/account\n", totalEx/yrs)
		return
	}
	pass, bust, timeout := 0, 0, 0
	var passDays []float64
	for _, ep := range episodes {
		switch ep.outcome {
		case "pass":
			pass++
			passDays = append(passDays, ep.days)
		case "bust":
			bust++
		default:
			timeout++
		}
	}
	sort.Float64s(passDays)
	median := 0.0
	if len(passDays) > 0 {
		median = passDays[len(passDays)/2]
	}
	span := float64(merged[len(merged)-1].CloseTime-warmEnd) / 86_400_000 / 365
	sleeve := "off"
	if ranker != nil {
		sleeve = fmt.Sprintf("%s top%d lb%d volTgt %.3f weekendOnly=%v positive=%v",
			*rotCoins, *rotTop, *rotLookback, *rotVolTarget, !*rotAlways, *rotPositive)
	}
	fmt.Printf("evalsim %s %s  %.1fy of history (%d primary bars)  ratchet trigger=%.3f trail=%.3f weekend-mult %.2f\n",
		*coin, *interval, span, primaryCount, *profitTrigger, *profitTrail, *weekendMult)
	fmt.Printf("rotation sleeve: %s\n", sleeve)
	fmt.Printf("episodes  %d:  pass %d (%.0f%%)  bust %d  timeout %d\n",
		len(episodes), pass, float64(pass)/float64(len(episodes))*100, bust, timeout)
	fmt.Printf("median days to pass  %.1f\n", median)
	fmt.Printf("passes per year of history  %.1f\n", float64(pass)/span)
}

func loadOI(dataDir string) map[string]float64 {
	out := map[string]float64{}
	b, err := os.ReadFile(dataDir + "/universe.json")
	if err != nil {
		return out
	}
	var rows []struct {
		Coin string  `json:"coin"`
		OI   float64 `json:"open_interest_usd"`
	}
	if json.Unmarshal(b, &rows) == nil {
		for _, r := range rows {
			out[r.Coin] = r.OI
		}
	}
	return out
}

func meanF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}
