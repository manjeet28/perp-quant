package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	ossignal "os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"perpquant/internal/backtest"
	"perpquant/internal/bias"
	"perpquant/internal/binance"
	"perpquant/internal/calendar"
	"perpquant/internal/config"
	"perpquant/internal/core"
	"perpquant/internal/crowding"
	"perpquant/internal/engine"
	"perpquant/internal/fp"
	"perpquant/internal/fp/stream"
	"perpquant/internal/mlgate"
	"perpquant/internal/risk"
	"perpquant/internal/rotation"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
	"perpquant/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "config file")
	live := flag.Bool("live", false, "actually place orders (default: dry-run decisions only)")
	interval := flag.String("interval", "1h", "candle interval")
	tsmN := flag.Int("tsm", 168, "TSM lookback bars")
	tsmThreshold := flag.Int("tsm-threshold", 0, "TSM conviction deadband in hundredths (25 = 0.25); >0 switches to pure filtered TSM")
	tsmBinary := flag.Bool("tsm-binary", false, "bang-bang: full size in signal direction above the threshold (speedrun)")
	donEntry := flag.Int("don-entry", 480, "Donchian entry bars")
	donExit := flag.Int("don-exit", 240, "Donchian exit bars")
	volBudget := flag.Float64("vol-budget", 0.33, "fraction of cushion for one daily sigma")
	cushionMult := flag.Float64("cushion-mult", 4, "max exposure per $ of cushion")
	riskSec := flag.Int("risk-interval", 60, "fast risk loop interval seconds (0 disables)")
	dailyVolTarget := flag.Float64("daily-vol-target", 0, "eval-speedrun mode: daily vol target as fraction of starting balance (e.g. 0.03); 0 = cushion-based sizing")
	schedulePath := flag.String("schedule", "", "hour-of-day size profile JSON from cmd/hourprofile (empty = trade all hours equally)")
	weekendMult := flag.Float64("weekend-mult", 1.0, "size multiplier on Sat/Sun UTC (weekend fat tails)")
	profitTrigger := flag.Float64("profit-trigger", 0, "ratchet: open-profit high-water (fraction of starting balance) that arms the profit lock; 0 disables")
	profitTrail := flag.Float64("profit-trail", 0.015, "ratchet: trail below high-water to lock (fraction of starting balance)")
	rotCoins := flag.String("rot-coins", "", "comma-separated alt symbols for the weekend rotation sleeve (empty = off)")
	rotTop := flag.Int("rot-top", 2, "rotation: hold the top-N alts")
	rotLookback := flag.Int("rot-lookback", 672, "rotation: trailing-return lookback bars")
	rotVolTarget := flag.Float64("rot-vol-target", 0.04, "rotation: sleeve daily vol target (split across picks)")
	rotAlways := flag.Bool("rot-always", false, "rotation active all week (default: weekends only)")
	rotPositive := flag.Bool("rot-positive", false, "rotation: only long alts with positive trailing return")
	maxGross := flag.Float64("max-gross", 0, "cap on total gross notional across markets (0 = off); keep within leverage*balance")
	minStopFrac := flag.Float64("min-stop-frac", 0, "block entries whose budget stop sits closer than this fraction of price (0 = off)")
	stopVolMult := flag.Float64("stop-vol-mult", 0, "raise the stop floor to mult x hourly vol (0 = off)")
	stopCooloff := flag.Duration("stop-cooloff", 0, "block re-entry for this long after a stop-out (0 = off)")
	calendarPath := flag.String("calendar", "", "macro calendar JSON from cmd/calendar; flatten and refuse entries around tier-1 prints (empty = off)")
	calPre := flag.Duration("cal-pre", 30*time.Minute, "flatten this long before a calendar event")
	calPost := flag.Duration("cal-post", 60*time.Minute, "stay flat this long after a calendar event")
	metaModel := flag.String("meta-model", "", "meta-gate model JSON from cmd/metatrain, applied to NEW entries on the primary market only (empty = off)")
	crowdGate := flag.Bool("crowding", false, "damp caps when funding z-score and 24h OI growth say positioning is crowded (funded-account risk gate)")
	entryDelay := flag.Duration("entry-delay", 0, "wait this long after candle close before acting (skips the top-of-hour volume burst)")
	netBetaCap := flag.Float64("net-beta-cap", 0, "cap on absolute net signed notional across the crypto cluster (0 = off)")
	rotRegime := flag.String("rot-regime", "off", "gate the sleeve on the primary signal: off | long (primary long only) | notflat")
	beTrigger := flag.Float64("be-trigger", 0, "breakeven lock: profit high-water fraction of start that arms the fixed lock (0 = off)")
	beLock := flag.Float64("be-lock", 0.003, "breakeven lock: fixed profit floor as fraction of start once armed")
	takeProfit := flag.Float64("take-profit", 0, "bank a position once open profit reaches this fraction of start (0 = off)")
	tradeRisk := flag.Float64("trade-risk", 0, "cap any single position stop budget at this fraction of start (0 = envelope share)")
	dailyTake := flag.Float64("daily-take", 0, "bank the day: flatten and pause once day PnL reaches this fraction of start (0 = off)")
	biasPath := flag.String("bias", "", "discretionary bias book JSON (see data/bias.example.json); machine executes declared theses with full risk stack")
	biasVolTarget := flag.Float64("bias-vol-target", 0.03, "daily vol target for each bias-book market once live vol is measured")
	biasMaxNotional := flag.Float64("bias-max-notional", 0, "hard notional cap per bias market (0 = account cap); binds until ~20 bars of live vol exist")
	steward := flag.Bool("steward", false, "protection-only mode: never enter, adopt and guard every open position (stops, breakeven, ratchet, take-profit, calendar, daily guards)")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if len(cfg.Markets) == 0 {
		log.Fatal("no markets configured")
	}
	primary := cfg.Markets[0]
	key, err := cfg.APIKey()
	if err != nil {
		log.Fatal(err)
	}
	api := fp.NewClient(cfg.BaseURL, key)

	ctx, cancel := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	acct, err := resolveAccount(ctx, api, cfg.AccountID)
	if err != nil {
		log.Fatal(err)
	}
	policy, err := api.GetTradingPolicy(ctx, acct.ID)
	if err != nil {
		log.Fatal(err)
	}
	if policy.ManualTradingBlocked || policy.OpeningExposureRestricted {
		log.Fatalf("account %s not tradable: blocked=%v restricted=%v", acct.AccountNumber, policy.ManualTradingBlocked, policy.OpeningExposureRestricted)
	}
	platformMkts, err := api.ListMarkets(ctx)
	if err != nil {
		log.Fatal(err)
	}
	specByID := map[string]*fp.Market{}
	for i := range platformMkts {
		specByID[platformMkts[i].MarketID] = &platformMkts[i]
	}

	if *steward {
		exec := &liveExec{
			api: api, accountID: acct.ID,
			dry: !*live, startBalance: acct.StartingBalance,
			profitTrigger: *profitTrigger, profitTrail: *profitTrail,
			beTrigger: *beTrigger, beLock: *beLock,
			mkts: map[string]*mstate{},
		}
		env := risk.New(risk.Limits{
			StartingBalance:     acct.StartingBalance,
			DailyLossPct:        cfg.Risk.DailyLossPct,
			MaxDrawdownPct:      cfg.Risk.MaxDrawdownPct,
			BufferPct:           cfg.Risk.BufferPct,
			MaxPositionNotional: cfg.Risk.MaxPositionNotional,
			MLLLockedToStart:    cfg.Risk.MLLLockedToStart,
		})
		var cal *calendar.Windows
		if *calendarPath != "" {
			if cal, err = calendar.NewFile(*calendarPath, *calPre, *calPost); err != nil {
				log.Fatal(err)
			}
			if next, ok := cal.Next(time.Now()); ok {
				log.Printf("macro calendar armed: next tier-1 %s at %s", next.Title, time.UnixMilli(next.Time).UTC().Format("2006-01-02 15:04 UTC"))
			}
		}
		log.Printf("account %s (%s/%s) start %.0f balance %.2f | STEWARD mode=%s | ratchet %.3f/%.3f be %.3f/%.3f take %.3f risk-cap %.3f mll-locked=%v",
			acct.AccountNumber, acct.Stage, acct.Status, acct.StartingBalance, acct.Balance, mode(*live),
			*profitTrigger, *profitTrail, *beTrigger, *beLock, *takeProfit, *tradeRisk, cfg.Risk.MLLLockedToStart)
		stewardLoop(ctx, api, exec, env, cal, stewardCfg{
			every: time.Duration(*riskSec) * time.Second, takeProfit: *takeProfit,
			tradeRisk: *tradeRisk, dailyTake: *dailyTake, dry: !*live,
		})
		return
	}

	sigSpec := signal.Spec{
		{Kind: "tsm", A: *tsmN, Weight: 0.5},
		{Kind: "donchian", A: *donEntry, B: *donExit, Weight: 0.5},
	}
	if *tsmThreshold > 0 {
		kind := "tsmf"
		if *tsmBinary {
			kind = "tsmb"
		}
		sigSpec = signal.Spec{{Kind: kind, A: *tsmN, B: *tsmThreshold, Weight: 1}}
	}
	primaryEns, err := sigSpec.Build()
	if err != nil {
		log.Fatal(err)
	}

	type mdef struct {
		market config.Market
		ens    *signal.Ensemble
		rot    bool
		bias   bool
	}
	defs := []mdef{{market: primary, ens: primaryEns}}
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
			m := config.Market{ID: primary.Provider + "|" + sym, Provider: primary.Provider, Coin: sym, Class: core.Crypto}
			if m.ID == primary.ID {
				continue
			}
			ens := &signal.Ensemble{Members: []signal.Weighted{{
				Signal: &rotation.Member{R: ranker, Market: m.ID}, Weight: 1,
			}}}
			defs = append(defs, mdef{market: m, ens: ens, rot: true})
		}
	}
	var biasStore *bias.Store
	if *biasPath != "" {
		biasStore, err = bias.Load(*biasPath)
		if err != nil {
			log.Fatal(err)
		}
		for _, mID := range biasStore.Markets() {
			dup := false
			for _, d := range defs {
				if d.market.ID == mID {
					dup = true
				}
			}
			if dup {
				continue
			}
			parts := strings.SplitN(mID, "|", 2)
			if len(parts) != 2 {
				log.Fatalf("bias market %q: want provider|symbol", mID)
			}
			ens := &signal.Ensemble{Members: []signal.Weighted{{
				Signal: &bias.Signal{S: biasStore, Market: mID}, Weight: 1,
			}}}
			defs = append(defs, mdef{market: config.Market{ID: mID, Provider: parts[0], Coin: parts[1], Class: core.Crypto}, ens: ens, bias: true})
		}
		log.Printf("bias book armed: %d markets from %s (vol target %.3f once measured)", len(biasStore.Markets()), *biasPath, *biasVolTarget)
	}
	for _, d := range defs {
		if specByID[d.market.ID] == nil {
			log.Fatalf("market %s not tradable on platform", d.market.ID)
		}
	}

	exec := &liveExec{
		api: api, accountID: acct.ID,
		leverage: cfg.Engine.Leverage, marginMode: cfg.Engine.MarginMode,
		slipTol:       cfg.Engine.SlippageTolBps,
		dry:           !*live,
		startBalance:  acct.StartingBalance,
		profitTrigger: *profitTrigger, profitTrail: *profitTrail,
		beTrigger: *beTrigger, beLock: *beLock,
		mkts: map[string]*mstate{},
	}
	for _, d := range defs {
		spec := specByID[d.market.ID]
		lev := cfg.Engine.Leverage
		if spec.MaxLeverage > 0 && spec.MaxLeverage < lev {
			lev = spec.MaxLeverage
		}
		exec.mkts[d.market.ID] = &mstate{sizeDecimals: spec.SizeDecimals, leverage: lev}
	}
	if err := exec.reconcile(ctx); err != nil {
		log.Fatal(err)
	}

	maxPosNotional := cfg.Risk.MaxPositionNotional
	if policy.Limits.MaxPositionValueUsd > 0 {
		maxPosNotional = math.Min(maxPosNotional, policy.Limits.MaxPositionValueUsd)
	}
	env := risk.New(risk.Limits{
		StartingBalance:     acct.StartingBalance,
		DailyLossPct:        cfg.Risk.DailyLossPct,
		MaxDrawdownPct:      cfg.Risk.MaxDrawdownPct,
		BufferPct:           cfg.Risk.BufferPct,
		MaxPositionNotional: maxPosNotional,
	})
	ctrl := sizing.NewController(sizing.Config{
		CushionMult:    *cushionMult,
		VolBudgetFrac:  *volBudget,
		MaxNotional:    maxPosNotional,
		DailyVolTarget: *dailyVolTarget,
	}, env)
	minNotional := math.Max(cfg.Engine.MinOrderNotional, policy.Limits.MinOrderNotionalUsd)
	schedule, err := loadSchedule(*schedulePath, *weekendMult)
	if err != nil {
		log.Fatal(err)
	}
	always := func(time.Time) float64 { return 1 }
	var mcfgs []engine.MarketConfig
	for _, d := range defs {
		mc := engine.MarketConfig{ID: d.market.ID, MaxNotional: maxPosNotional, Ensemble: d.ens}
		if d.rot {
			mc.Schedule = always
			ctrl.SetTarget(d.market.ID, *rotVolTarget/float64(*rotTop))
		}
		if d.bias {
			mc.Schedule = always
			ctrl.SetTarget(d.market.ID, *biasVolTarget)
			if *biasMaxNotional > 0 {
				mc.MaxNotional = *biasMaxNotional
			}
		}
		mcfgs = append(mcfgs, mc)
	}
	var riskWindow func(time.Time) (bool, string)
	var cal *calendar.Windows
	if *calendarPath != "" {
		cal, err = calendar.NewFile(*calendarPath, *calPre, *calPost)
		if err != nil {
			log.Fatal(err)
		}
		riskWindow = cal.Active
		if next, ok := cal.Next(time.Now()); ok {
			log.Printf("macro calendar armed: next tier-1 %s at %s (window -%s/+%s)",
				next.Title, time.UnixMilli(next.Time).UTC().Format("2006-01-02 15:04 UTC"), *calPre, *calPost)
		} else {
			log.Printf("WARNING: macro calendar %s has no upcoming events yet; auto-refresh every 12h", *calendarPath)
		}
		go func(path string) {
			ticker := time.NewTicker(12 * time.Hour)
			defer ticker.Stop()
			for {
				if _, upcoming, err := calendar.RefreshFile(path, 30); err != nil {
					log.Printf("calendar refresh: %v", err)
				} else if next, ok := cal.Next(time.Now()); ok {
					log.Printf("calendar refreshed: %d upcoming, next %s at %s", upcoming,
						next.Title, time.UnixMilli(next.Time).UTC().Format("2006-01-02 15:04 UTC"))
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}(*calendarPath)
	}
	eng := engine.New(engine.Config{
		RebalanceFrac:    cfg.Engine.RebalanceFrac,
		MinOrderNotional: minNotional,
		MaxGrossNotional: *maxGross,
		NetExposureCap:   *netBetaCap,
		Schedule:         schedule,
		MinStopFrac:      *minStopFrac,
		StopVolMult:      *stopVolMult,
		StopCooloff:      *stopCooloff,
		RiskWindow:       riskWindow,
		TakeProfitFrac:   *takeProfit,
		TradeRiskFrac:    *tradeRisk,
	}, mcfgs, env, exec)
	eng.Sizer = ctrl

	var gate *mlgate.LiveGate
	if *metaModel != "" {
		model, err := mlgate.Load(*metaModel)
		if err != nil {
			log.Fatal(err)
		}
		gate = mlgate.NewLiveGate(model, *tsmN, float64(*tsmThreshold)/100)
		log.Printf("meta-gate armed on %s: skip<%.3f half<%.3f", primary.ID, model.SkipBelow, model.HalfBelow)
	}

	rt := map[string]*mktRT{}
	warmTotal := 0
	for _, d := range defs {
		vt := newVolTracker(d.market.ID, *interval, ctrl)
		var g *mlgate.LiveGate
		if d.market.ID == primary.ID {
			g = gate
		}
		n := warmup(cfg, d.market, *interval, d.ens, vt, g)
		warmTotal += n
		rt[d.market.ID] = &mktRT{ens: d.ens, vt: vt, gate: g, primary: d.market.ID == primary.ID}
		if !d.ens.Ready() {
			log.Printf("WARNING: %s ensemble not warm (%d bars journaled); it will not trade until ready", d.market.ID, n)
		}
	}
	if gate != nil {
		for _, fp := range loadFundingTail(cfg.DataDir, primary.Provider, primary.Coin, 90) {
			gate.PushFunding(fp.Time, fp.Rate)
		}
	}

	var crowd map[string]*crowding.Tracker
	if *crowdGate {
		crowd = map[string]*crowding.Tracker{}
		for _, d := range defs {
			tr := crowding.New()
			for _, fp := range loadFundingTail(cfg.DataDir, d.market.Provider, d.market.Coin, 90) {
				tr.AddFunding(fp.Rate)
			}
			crowd[d.market.ID] = tr
		}
		log.Printf("crowding gate armed on %d markets (OI baseline needs ~24h of samples)", len(crowd))
	}
	if gate != nil || crowd != nil {
		fm := make([]config.Market, 0, len(defs))
		for _, d := range defs {
			fm = append(fm, d.market)
		}
		go fundingLoop(ctx, fm, primary.ID, gate, crowd, ctrl)
	}
	sleeve := "off"
	if ranker != nil {
		sleeve = fmt.Sprintf("%s top%d lb%d volTgt %.3f weekendOnly=%v positive=%v",
			*rotCoins, *rotTop, *rotLookback, *rotVolTarget, !*rotAlways, *rotPositive)
	}
	log.Printf("account %s (%s/%s) start %.0f balance %.2f | %s %s | rotation %s | warmed %d bars | %s mode=%s",
		acct.AccountNumber, acct.Stage, acct.Status, acct.StartingBalance, acct.Balance,
		primary.ID, sigSpec.String(), sleeve, warmTotal, *interval, mode(*live))

	var regimeUpdate func()
	if ranker != nil && *rotRegime != "off" {
		mode := *rotRegime
		regimeUpdate = func() {
			s := primaryEns.Score()
			ranker.SetRegimeOK((mode == "long" && s > 0) || (mode == "notflat" && s != 0))
		}
		regimeUpdate()
		log.Printf("sleeve regime gate: %s (primary score %+.2f)", mode, primaryEns.Score())
	}

	marketIDs := make([]string, 0, len(defs))
	streamMkts := make([]config.Market, 0, len(defs))
	for _, d := range defs {
		marketIDs = append(marketIDs, d.market.ID)
		streamMkts = append(streamMkts, d.market)
	}
	go riskLoop(ctx, api, eng, exec, marketIDs, cal, *tradeRisk, time.Duration(*riskSec)*time.Second)
	if biasStore != nil {
		biasMkts := []string{}
		for _, d := range defs {
			if d.bias {
				biasMkts = append(biasMkts, d.market.ID)
			}
		}
		go func() {
			last := biasStore.Version()
			t := time.NewTicker(20 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
				v := biasStore.Version()
				if v == last {
					continue
				}
				last = v
				log.Printf("bias book changed: re-evaluating %d markets now", len(biasMkts))
				for _, mID := range biasMkts {
					pctx, pcancel := context.WithTimeout(ctx, 30*time.Second)
					quote, qerr := api.GetQuote(pctx, mID, "", 0)
					if qerr == nil {
						if perr := eng.Poke(pctx, mID, quote.Mid); perr != nil {
							log.Printf("bias poke %s: %v", mID, perr)
						}
					}
					pcancel()
				}
			}
		}()
	}

	backoffSec := 1
	for ctx.Err() == nil {
		err := runStream(ctx, cfg, streamMkts, *interval, eng, rt, exec, ctrl, *entryDelay, primary.ID, regimeUpdate)
		if ctx.Err() != nil {
			break
		}
		log.Printf("stream error: %v; reconnecting in %ds", err, backoffSec)
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(backoffSec) * time.Second):
		}
		if backoffSec < 60 {
			backoffSec *= 2
		}
	}
	log.Println("forward loop stopped")
}

// riskLoop is the fast lane: every tick it refreshes equity, enforces stops
// engine-side, and keeps one server-side stop-loss per open position sized to
// that position's share of the live budget.
func riskLoop(ctx context.Context, api *fp.Client, eng *engine.Engine, exec *liveExec, marketIDs []string, cal *calendar.Windows, tradeRisk float64, every time.Duration) {
	if every <= 0 {
		return
	}
	configured := map[string]bool{}
	for _, id := range marketIDs {
		configured[id] = true
	}
	log.Printf("risk loop armed: every %s, server-side stop maintenance on %d markets", every, len(marketIDs))
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	var lastStaleWarn time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if cal != nil && time.Since(lastStaleWarn) > 6*time.Hour && cal.Stale(time.Now()) {
			log.Printf("WARNING: macro calendar exhausted — run bin/calendar to refresh (loop is flying without event cover)")
			lastStaleWarn = time.Now()
		}
		tctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		budget, err := eng.RiskTick(tctx, time.Now())
		if err != nil {
			log.Printf("risk tick: %v", err)
			cancel()
			continue
		}
		positions, err := api.ListPositions(tctx, exec.accountID, "open")
		if err != nil {
			log.Printf("risk tick positions: %v", err)
			cancel()
			continue
		}
		if !exec.dry {
			exec.syncFromPositions(positions)
		}
		type openPos struct {
			pos fp.Position
			mid float64
		}
		var open []openPos
		gross, quoteFailed := 0.0, false
		for _, p := range positions {
			if !configured[p.MarketID] || p.Size == 0 {
				continue
			}
			quote, err := api.GetQuote(tctx, p.MarketID, "", 0)
			if err != nil {
				log.Printf("risk tick quote %s: %v", p.MarketID, err)
				quoteFailed = true
				break
			}
			open = append(open, openPos{pos: p, mid: quote.Mid})
			gross += p.Size * quote.Mid
		}
		if !quoteFailed && gross > 0 {
			for _, o := range open {
				share := o.pos.Size * o.mid / gross
				b := budget * share
				if tradeRisk > 0 && b > tradeRisk*exec.startBalance {
					b = tradeRisk * exec.startBalance
				}
				if err := exec.MaintainStopFor(tctx, o.pos, o.mid, b); err != nil {
					log.Printf("stop maintenance %s: %v", o.pos.MarketID, err)
				}
			}
		}
		cancel()
	}
}

type mktRT struct {
	ens     *signal.Ensemble
	vt      *volTracker
	gate    *mlgate.LiveGate
	primary bool
}

func warmup(cfg config.Config, market config.Market, interval string, ens *signal.Ensemble, vt *volTracker, gate *mlgate.LiveGate) int {
	candles, err := store.ReadCandles(cfg.DataDir, market.Provider, market.Coin, interval)
	if err != nil || len(candles) == 0 {
		return 0
	}
	for _, c := range candles {
		ens.Update(c)
		vt.observe(c)
		if gate != nil && c.Final {
			gate.OnClose(c.CloseTime, c.Close)
		}
	}
	return len(candles)
}

func loadFundingTail(dataDir, provider, coin string, n int) []store.FundingPoint {
	rows, err := store.ReadJSONL[store.FundingPoint](fmt.Sprintf("%s/%s/%s/funding.bv.ndjson.gz", dataDir, provider, coin))
	if err != nil || len(rows) == 0 {
		return nil
	}
	if len(rows) > n {
		rows = rows[len(rows)-n:]
	}
	return rows
}

// fundingLoop polls public Binance futures data every 15 minutes: settled
// funding prints feed the meta-gate and crowding trackers, open interest
// feeds the crowding gate's 24h growth baseline.
func fundingLoop(ctx context.Context, markets []config.Market, primaryID string, gate *mlgate.LiveGate, crowd map[string]*crowding.Tracker, ctrl *sizing.Controller) {
	lastPrint := map[string]int64{}
	lastMult := map[string]float64{}
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		for _, m := range markets {
			if m.Provider != "binance" {
				continue
			}
			prints, err := binance.LastFunding(m.Coin, 1)
			if err == nil && len(prints) > 0 && prints[0].Time > lastPrint[m.ID] {
				lastPrint[m.ID] = prints[0].Time
				if gate != nil && m.ID == primaryID {
					gate.PushFunding(prints[0].Time, prints[0].Rate)
				}
				if crowd != nil {
					crowd[m.ID].AddFunding(prints[0].Rate)
				}
			}
			if crowd == nil {
				continue
			}
			oi, err := binance.OpenInterest(m.Coin)
			if err != nil {
				continue
			}
			now := time.Now().UnixMilli()
			crowd[m.ID].AddOI(now, oi)
			fundZ, doi, ready := crowd[m.ID].Snapshot(now)
			mult := 1.0
			if ready {
				mult = crowding.Mult(fundZ, doi)
			}
			ctrl.SetDamp(m.ID, "crowd", mult)
			if mult != lastMult[m.ID] && (mult < 1 || lastMult[m.ID] != 0) {
				log.Printf("crowding %s: fundZ %+.2f dOI24h %+.1f%% -> damp %.2f", m.ID, fundZ, doi*100, mult)
			}
			lastMult[m.ID] = mult
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func loadSchedule(path string, weekendMult float64) (func(time.Time) float64, error) {
	if path == "" && weekendMult == 1.0 {
		return nil, nil
	}
	if path == "" {
		return func(t time.Time) float64 {
			if wd := t.UTC().Weekday(); wd == time.Saturday || wd == time.Sunday {
				return weekendMult
			}
			return 1
		}, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var profile struct {
		Multipliers [24]float64 `json:"multipliers"`
	}
	if err := json.Unmarshal(b, &profile); err != nil {
		return nil, err
	}
	log.Printf("hour-of-day schedule loaded from %s", path)
	return func(t time.Time) float64 {
		m := profile.Multipliers[t.UTC().Hour()]
		if wd := t.UTC().Weekday(); wd == time.Saturday || wd == time.Sunday {
			m *= weekendMult
		}
		return m
	}, nil
}

func mode(live bool) string {
	if live {
		return "LIVE"
	}
	return "dry-run"
}

func resolveAccount(ctx context.Context, api *fp.Client, id string) (fp.Account, error) {
	if id != "" {
		return api.GetAccount(ctx, id)
	}
	accounts, err := api.ListAccounts(ctx)
	if err != nil {
		return fp.Account{}, err
	}
	for _, a := range accounts {
		if a.Status == "active" {
			return api.GetAccount(ctx, a.ID)
		}
	}
	return fp.Account{}, fmt.Errorf("no active account found")
}

func runStream(ctx context.Context, cfg config.Config, markets []config.Market, interval string, eng *engine.Engine, rt map[string]*mktRT, exec *liveExec, ctrl *sizing.Controller, entryDelay time.Duration, primaryID string, regimeUpdate func()) error {
	client, err := stream.Dial(ctx, cfg.StreamURL)
	if err != nil {
		return err
	}
	defer client.Close()
	symbols := make([]string, 0, len(markets))
	providers := map[string]bool{}
	for _, m := range markets {
		symbols = append(symbols, m.Coin)
		providers[m.Provider] = true
	}
	provs := make([]string, 0, len(providers))
	for p := range providers {
		provs = append(provs, p)
	}
	if _, err := client.Subscribe("candles", stream.SubPayload{
		Symbols: symbols, Providers: provs, Intervals: []string{interval},
	}); err != nil {
		return err
	}
	iv := time.Duration(backtest.IntervalSeconds(interval)) * time.Second
	watchdog := time.NewTimer(iv + 30*time.Minute)
	defer watchdog.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-client.Errs():
			return err
		case <-watchdog.C:
			return fmt.Errorf("candle watchdog: no final candle for %s — forcing reconnect", iv+30*time.Minute)
		case ev, ok := <-client.Events():
			if !ok {
				return fmt.Errorf("stream closed")
			}
			if ev.Candle == nil || !ev.Candle.IsFinal {
				continue
			}
			c := ev.Candle.Core()
			key := c.Provider + "|" + c.Symbol
			m := rt[key]
			if m == nil {
				continue
			}
			if c.Final {
				if !watchdog.Stop() {
					select {
					case <-watchdog.C:
					default:
					}
				}
				watchdog.Reset(iv + 30*time.Minute)
			}
			m.vt.observe(c)
			fresh := time.Since(time.UnixMilli(c.CloseTime)) <= 5*time.Minute
			if m.gate != nil && c.Final {
				mult, prob, dir := m.gate.OnClose(c.CloseTime, c.Close)
				if fresh {
					if pos, _ := exec.Position(key); pos != 0 {
						ctrl.SetDamp(key, "meta", 1)
					} else {
						ctrl.SetDamp(key, "meta", mult)
						if mult < 1 {
							log.Printf("meta-gate %s: p %.3f dir %+.0f -> entry mult %.1f", key, prob, dir, mult)
						}
					}
				}
			}
			if !fresh {
				// retained replay after reconnect, or a closed TradFi market:
				// learn from the candle but never trade on a stale mark
				m.ens.Update(c)
				continue
			}
			if entryDelay > 0 {
				target := time.UnixMilli(c.CloseTime).Add(entryDelay)
				if wait := time.Until(target); wait > 0 && wait < 5*time.Minute {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(wait):
					}
				}
			}
			if err := eng.OnCandle(ctx, c); err != nil {
				log.Printf("engine: %v", err)
			}
			pos, _ := exec.Position(key)
			log.Printf("decision %s: score %+.2f pos %.6f close %.4f", key, m.ens.Score(), pos, c.Close)
			if regimeUpdate != nil && key == primaryID {
				regimeUpdate()
			}
			if eng.Stopped() {
				return fmt.Errorf("engine risk-stopped; manual review required")
			}
		}
	}
}

type volTracker struct {
	marketID   string
	ctrl       *sizing.Controller
	prevClose  float64
	variance   float64
	seen       int
	barsPerDay float64
}

func newVolTracker(marketID, interval string, ctrl *sizing.Controller) *volTracker {
	return &volTracker{marketID: marketID, ctrl: ctrl, barsPerDay: 86400 / backtest.IntervalSeconds(interval)}
}

func (v *volTracker) observe(c core.Candle) {
	if !c.Final {
		return
	}
	if v.prevClose > 0 && c.Close > 0 {
		r := c.Close/v.prevClose - 1
		sq := r * r
		if v.seen == 0 {
			v.variance = sq
		} else {
			v.variance = 0.97*v.variance + 0.03*sq
		}
		v.seen++
		if v.seen >= 20 {
			v.ctrl.SetVol(v.marketID, math.Sqrt(v.variance*v.barsPerDay))
		}
	}
	v.prevClose = c.Close
}

type mstate struct {
	pos, entry, profitHW float64
	sizeDecimals         int
	leverage             float64
}

type liveExec struct {
	api        *fp.Client
	accountID  string
	leverage   float64
	marginMode string
	slipTol    float64
	dry        bool

	startBalance  float64
	profitTrigger float64
	profitTrail   float64
	beTrigger     float64
	beLock        float64

	mu           sync.Mutex
	mkts         map[string]*mstate
	lastEquity   float64
	lastEquityAt time.Time
	seq          int
}

func (l *liveExec) state(market string) *mstate {
	st, ok := l.mkts[market]
	if !ok {
		st = &mstate{}
		l.mkts[market] = st
	}
	return st
}

func (l *liveExec) reconcile(ctx context.Context) error {
	positions, err := l.api.ListPositions(ctx, l.accountID, "open")
	if err != nil {
		return err
	}
	l.syncFromPositions(positions)
	return nil
}

// syncFromPositions makes local state match the server: server-side stop
// fills and external closes are discovered here.
func (l *liveExec) syncFromPositions(positions []fp.Position) {
	l.mu.Lock()
	defer l.mu.Unlock()
	server := map[string]fp.Position{}
	for _, p := range positions {
		if _, ok := l.mkts[p.MarketID]; ok {
			server[p.MarketID] = p
		}
	}
	for market, st := range l.mkts {
		p, open := server[market]
		if !open {
			if st.pos != 0 {
				log.Printf("position sync %s: server shows flat (stop fill or external close); clearing local %.6f", market, st.pos)
				st.pos, st.entry, st.profitHW = 0, 0, 0
			}
			continue
		}
		signed := p.Size
		if p.Side == "short" {
			signed = -signed
		}
		if math.Abs(signed-st.pos) > 1e-9 {
			log.Printf("position sync %s: local %.6f -> server %.6f", market, st.pos, signed)
			if st.pos == 0 || (st.pos > 0) != (signed > 0) {
				st.profitHW = 0
			}
			st.pos, st.entry = signed, p.EntryPrice
		}
	}
}

func (l *liveExec) Position(market string) (float64, float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.state(market)
	return st.pos, st.entry
}

func (l *liveExec) Equity(_ map[string]float64) float64 {
	l.mu.Lock()
	if time.Since(l.lastEquityAt) < 15*time.Second {
		eq := l.lastEquity
		l.mu.Unlock()
		return eq
	}
	l.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	acct, err := l.api.GetAccount(ctx, l.accountID)
	if err != nil || acct.Risk == nil || acct.Risk.Equity == nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.lastEquity != 0 {
			return l.lastEquity
		}
		return acct.Balance
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lastEquity = *acct.Risk.Equity
	l.lastEquityAt = time.Now()
	return l.lastEquity
}

func (l *liveExec) Trade(ctx context.Context, market string, side core.Side, size, mark float64) error {
	l.mu.Lock()
	st := l.state(market)
	decimals, lev := st.sizeDecimals, st.leverage
	if lev <= 0 {
		lev = l.leverage
	}
	l.mu.Unlock()
	size = roundDown(size, decimals)
	if size <= 0 {
		return nil
	}
	if l.dry {
		log.Printf("DRY %s %s %.6f @ ~%.2f", side, market, size, mark)
		l.applyLocal(market, side, size, mark)
		return nil
	}
	quote, err := l.api.GetQuote(ctx, market, string(side), size)
	if err != nil {
		return err
	}
	if quote.Fillable != nil && !*quote.Fillable {
		return fmt.Errorf("unfillable: %s", quote.UnfillableReason)
	}
	l.mu.Lock()
	l.seq++
	seq := l.seq
	l.mu.Unlock()
	req := fp.CreateOrderRequest{
		ClientOrderID:        fmt.Sprintf("pq:%s:%d:%d", market, time.Now().UnixMilli(), seq),
		AccountID:            l.accountID,
		MarketID:             market,
		Side:                 string(side),
		Size:                 size,
		ExpectedPrice:        quote.Mid,
		Leverage:             lev,
		MarginMode:           l.marginMode,
		SlippageToleranceBps: l.slipTol,
	}
	order, err := l.api.PlaceOrder(ctx, req, "")
	if err != nil {
		return err
	}
	final, err := l.api.WaitTerminal(ctx, order.ID, 2*time.Second)
	if err != nil {
		return err
	}
	if final.Status != "filled" {
		return fmt.Errorf("order %s: %s %s", final.ID, final.Status, final.RejectReason)
	}
	filled := final.FilledSize
	if filled == 0 {
		filled = final.Size
	}
	log.Printf("FILL %s %s %.6f @ %.2f fee %.4f", side, market, filled, final.FillPrice, final.Fee)
	l.applyLocal(market, side, filled, final.FillPrice)
	return nil
}

func (l *liveExec) Flatten(ctx context.Context, market string, mark float64) error {
	if l.dry {
		l.mu.Lock()
		st := l.state(market)
		log.Printf("DRY flatten %s (%.6f)", market, st.pos)
		st.pos, st.entry, st.profitHW = 0, 0, 0
		l.mu.Unlock()
		return nil
	}
	positions, err := l.api.ListPositions(ctx, l.accountID, "open")
	if err != nil {
		return err
	}
	for _, p := range positions {
		if p.MarketID != market {
			continue
		}
		if _, err := l.api.ClosePosition(ctx, p.ID, 0, mark, "", ""); err != nil {
			return err
		}
	}
	return l.reconcile(ctx)
}

// MaintainStopFor reconciles one server-side stop-loss for an open position
// to its share of the budget: the platform's engine, not our candle loop,
// guards the gap between ticks.
func (l *liveExec) MaintainStopFor(ctx context.Context, pos fp.Position, mark, budget float64) error {
	signed := pos.Size
	if pos.Side == "short" {
		signed = -signed
	}
	l.mu.Lock()
	st := l.state(pos.MarketID)
	unreal := (mark - pos.EntryPrice) * signed
	if unreal > st.profitHW {
		st.profitHW = unreal
	}
	hw := st.profitHW
	l.mu.Unlock()
	want := sizing.StopPrice(signed, mark, budget)
	if l.profitTrigger > 0 {
		lock := sizing.RatchetLock(hw, l.profitTrigger*l.startBalance, l.profitTrail*l.startBalance)
		if lockStop := sizing.LockStopPrice(signed, pos.EntryPrice, lock); lockStop > 0 {
			want = sizing.TighterStop(signed, want, lockStop)
		}
	}
	if l.beTrigger > 0 && hw >= l.beTrigger*l.startBalance {
		if beStop := sizing.LockStopPrice(signed, pos.EntryPrice, l.beLock*l.startBalance); beStop > 0 {
			want = sizing.TighterStop(signed, want, beStop)
		}
	}
	exits, err := l.api.WorkingExitOrders(ctx, l.accountID, pos.MarketID)
	if err != nil {
		return err
	}
	snapshot := make([]fp.ExitSnapshot, 0, len(exits))
	var sl *fp.Order
	extras := []string{}
	for i := range exits {
		o := exits[i]
		price := o.TriggerPrice
		if price == 0 {
			price = o.LimitPrice
		}
		snapshot = append(snapshot, fp.ExitSnapshot{OrderID: o.ID, ExecutionType: "market", Price: price, Size: o.Size})
		isSL := (signed > 0 && price < mark) || (signed < 0 && price > mark)
		if isSL && sl == nil {
			sl = &exits[i]
		} else {
			extras = append(extras, o.ID)
		}
	}
	var ops []fp.ExitOp
	for _, id := range extras {
		ops = append(ops, fp.ExitOp{Kind: "cancel", OrderID: id})
	}
	switch {
	case want <= 0:
		if sl != nil {
			ops = append(ops, fp.ExitOp{Kind: "cancel", OrderID: sl.ID})
		}
	case sl == nil:
		ops = append(ops, fp.ExitOp{Kind: "place", Group: "sl", ExecutionType: "market", Price: want, Size: math.Abs(signed)})
	default:
		cur := sl.TriggerPrice
		if cur == 0 {
			cur = sl.LimitPrice
		}
		drift := math.Abs(cur-want) / mark
		sizeOff := math.Abs(sl.Size-math.Abs(signed)) > math.Abs(signed)*0.01
		if drift > 0.0015 || sizeOff {
			ops = append(ops, fp.ExitOp{Kind: "modify", OrderID: sl.ID, Price: want, Size: math.Abs(signed)})
		}
	}
	if len(ops) == 0 {
		return nil
	}
	if l.dry {
		log.Printf("DRY stop-loss %s ops %d (want %.2f, budget %.2f)", pos.MarketID, len(ops), want, budget)
		return nil
	}
	if _, err := l.api.ReplaceExitOrders(ctx, pos.ID, math.Abs(signed), snapshot, ops); err != nil {
		if apiErr, ok := err.(*fp.APIError); ok && apiErr.Status == 409 {
			log.Printf("stop-loss snapshot stale (%s), will retry next tick", pos.MarketID)
			return nil
		}
		return err
	}
	log.Printf("stop-loss set: %s %.2f (budget %.2f, pos %.6f)", pos.MarketID, want, budget, signed)
	return nil
}

func (l *liveExec) applyLocal(market string, side core.Side, size, price float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.state(market)
	signed := size
	if side == core.Sell {
		signed = -size
	}
	newPos := st.pos + signed
	if st.pos == 0 || (st.pos > 0) == (newPos > 0) && math.Abs(newPos) > math.Abs(st.pos) {
		st.entry = price
	}
	if st.pos == 0 || (st.pos > 0) != (newPos > 0) {
		st.profitHW = 0
	}
	st.pos = newPos
	if math.Abs(st.pos) < 1e-12 {
		st.pos, st.entry = 0, 0
	}
}

func roundDown(v float64, decimals int) float64 {
	p, _ := strconv.ParseFloat("1e"+strconv.Itoa(decimals), 64)
	return math.Floor(v*p) / p
}
