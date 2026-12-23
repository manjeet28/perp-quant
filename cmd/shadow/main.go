package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	ossignal "os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"perpquant/internal/config"
	"perpquant/internal/core"
	"perpquant/internal/engine"
	"perpquant/internal/execsim"
	"perpquant/internal/fp/stream"
	"perpquant/internal/perf"
	"perpquant/internal/risk"
	"perpquant/internal/rotation"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
	"perpquant/internal/store"
)

// shadow runs challenger configs against live candles with zero capital:
// the champion/challenger pattern (AHL). Each config's hourly equity is
// appended to shadow/<name>.ndjson; -report prints rolling performance and
// the pre-registered decay verdicts.
type shadowConfig struct {
	Champion     string      `json:"champion"`
	MinSharpe30d float64     `json:"min_sharpe_30d"`
	MinSharpe90d float64     `json:"min_sharpe_90d"`
	Configs      []cfgConfig `json:"configs"`
}

type cfgConfig struct {
	Name           string  `json:"name"`
	TsmN           int     `json:"tsm_n"`
	TsmThreshold   int     `json:"tsm_threshold"`
	Binary         bool    `json:"binary"`
	DailyVolTarget float64 `json:"daily_vol_target"`
	CushionMult    float64 `json:"cushion_mult"`
	WeekendMult    float64 `json:"weekend_mult"`
	ProfitTrigger  float64 `json:"profit_trigger"`
	ProfitTrail    float64 `json:"profit_trail"`
	RotCoins       string  `json:"rot_coins"`
	RotTop         int     `json:"rot_top"`
	RotVolTarget   float64 `json:"rot_vol_target"`
}

func main() {
	cfgPath := flag.String("config", "shadow.json", "shadow config file")
	appPath := flag.String("app-config", "config.yaml", "platform config (stream URL, data dir)")
	report := flag.Bool("report", false, "print rolling performance and decay verdicts, then exit")
	outDir := flag.String("out", "shadow", "equity output directory")
	flag.Parse()

	b, err := os.ReadFile(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	var sc shadowConfig
	if err := json.Unmarshal(b, &sc); err != nil {
		log.Fatal(err)
	}
	if *report {
		runReport(sc, *outDir)
		return
	}

	app, err := config.Load(*appPath)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	type book struct {
		cfg  cfgConfig
		eng  *engine.Engine
		acct *execsim.Account
		ctrl *sizing.Controller
		out  *os.File
	}
	coinSet := map[string]bool{"BTCUSDT": true}
	for _, c := range sc.Configs {
		for _, sym := range strings.Split(c.RotCoins, ",") {
			if sym = strings.TrimSpace(sym); sym != "" {
				coinSet[sym] = true
			}
		}
	}
	coins := make([]string, 0, len(coinSet))
	for c := range coinSet {
		coins = append(coins, c)
	}
	sort.Strings(coins)

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	var books []*book
	ensByBook := map[string]map[string]*signal.Ensemble{}
	for _, c := range sc.Configs {
		specs := map[string]execsim.MarketSpec{}
		var mcfgs []engine.MarketConfig
		enss := map[string]*signal.Ensemble{}

		kind := "tsmf"
		if c.Binary {
			kind = "tsmb"
		}
		primEns, err := signal.Spec{{Kind: kind, A: c.TsmN, B: c.TsmThreshold, Weight: 1}}.Build()
		if err != nil {
			log.Fatal(err)
		}
		specs["binance|BTCUSDT"] = execsim.MarketSpec{Class: core.Crypto, OpenInterestUsd: 8e9}
		mcfgs = append(mcfgs, engine.MarketConfig{ID: "binance|BTCUSDT", MaxNotional: 290_000, Ensemble: primEns})
		enss["binance|BTCUSDT"] = primEns

		if c.RotCoins != "" {
			ranker := rotation.New(rotation.Config{LookbackBars: 672, TopN: c.RotTop, WeekendOnly: true})
			for _, sym := range strings.Split(c.RotCoins, ",") {
				if sym = strings.TrimSpace(sym); sym == "" {
					continue
				}
				id := "binance|" + sym
				ens := &signal.Ensemble{Members: []signal.Weighted{{Signal: &rotation.Member{R: ranker, Market: id}, Weight: 1}}}
				specs[id] = execsim.MarketSpec{Class: core.Crypto, OpenInterestUsd: 3e8}
				always := func(time.Time) float64 { return 1 }
				mcfgs = append(mcfgs, engine.MarketConfig{ID: id, MaxNotional: 290_000, Ensemble: ens, Schedule: always})
				enss[id] = ens
			}
		}
		acct := execsim.NewAccount(100_000, specs)
		exec := &execsim.Adapter{Acct: acct}
		// deliberately loose envelope: shadows measure signal PnL, not stops
		env := risk.New(risk.Limits{StartingBalance: 100_000, DailyLossPct: 90, MaxDrawdownPct: 95, BufferPct: 0, MaxPositionNotional: 290_000})
		ctrl := sizing.NewController(sizing.Config{
			CushionMult: c.CushionMult, VolBudgetFrac: 0.33, MaxNotional: 290_000, DailyVolTarget: c.DailyVolTarget,
		}, env)
		for id := range enss {
			if id != "binance|BTCUSDT" && c.RotTop > 0 {
				ctrl.SetTarget(id, c.RotVolTarget/float64(c.RotTop))
			}
		}
		var schedule func(time.Time) float64
		if c.WeekendMult != 0 && c.WeekendMult != 1 {
			wm := c.WeekendMult
			schedule = func(t time.Time) float64 {
				if wd := t.UTC().Weekday(); wd == time.Saturday || wd == time.Sunday {
					return wm
				}
				return 1
			}
		}
		eng := engine.New(engine.Config{
			RebalanceFrac: 0.10, MinOrderNotional: 100, Schedule: schedule,
			EmulateStops: true, ProfitTriggerFrac: c.ProfitTrigger, ProfitTrailFrac: c.ProfitTrail,
		}, mcfgs, env, exec)
		eng.Sizer = ctrl
		eng.Log = log.New(io.Discard, "", 0)

		out, err := os.OpenFile(filepath.Join(*outDir, c.Name+".ndjson"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			log.Fatal(err)
		}
		books = append(books, &book{cfg: c, eng: eng, acct: acct, ctrl: ctrl, out: out})
		ensByBook[c.Name] = enss
	}

	// shared vol trackers (per market) feed every book's controller
	vols := map[string]*ewma{}
	marks := map[string]float64{}
	warmed := 0
	for _, coin := range coins {
		id := "binance|" + coin
		vols[id] = newEWMA()
		candles, err := store.ReadCandles(app.DataDir, "binance", coin, "1h")
		if err != nil {
			continue
		}
		for _, c := range candles {
			for _, bk := range books {
				if ens := ensByBook[bk.cfg.Name][id]; ens != nil {
					ens.Update(c)
				}
			}
			vols[id].observe(c.Close)
		}
		warmed += len(candles)
	}
	log.Printf("shadow: %d books, %d coins, warmed %d bars", len(books), len(coins), warmed)

	ctxDone := ctx.Done()
	backoff := 1
	lastDecayCheck := time.Now()
	for ctx.Err() == nil {
		err := func() error {
			client, err := stream.Dial(ctx, app.StreamURL)
			if err != nil {
				return err
			}
			defer client.Close()
			if _, err := client.Subscribe("candles", stream.SubPayload{
				Symbols: coins, Providers: []string{"binance"}, Intervals: []string{"1h"},
			}); err != nil {
				return err
			}
			for {
				select {
				case <-ctxDone:
					return ctx.Err()
				case err := <-client.Errs():
					return err
				case ev, ok := <-client.Events():
					if !ok {
						return fmt.Errorf("stream closed")
					}
					if ev.Candle == nil || !ev.Candle.IsFinal {
						continue
					}
					c := ev.Candle.Core()
					id := c.Provider + "|" + c.Symbol
					if vols[id] == nil {
						continue
					}
					vols[id].observe(c.Close)
					marks[id] = c.Close
					stale := time.Since(time.UnixMilli(c.CloseTime)) > 5*time.Minute
					for _, bk := range books {
						if ens := ensByBook[bk.cfg.Name][id]; ens == nil {
							continue
						}
						if dv := vols[id].daily(); dv > 0 {
							bk.ctrl.SetVol(id, dv)
						}
						if stale {
							ensByBook[bk.cfg.Name][id].Update(c)
							continue
						}
						if err := bk.eng.OnCandle(ctx, c); err != nil {
							log.Printf("shadow %s: %v", bk.cfg.Name, err)
						}
						eq := bk.acct.Equity(marks)
						line, _ := json.Marshal(perf.Point{T: c.CloseTime, Eq: eq})
						bk.out.Write(append(line, '\n'))
					}
					if time.Since(lastDecayCheck) > 24*time.Hour {
						lastDecayCheck = time.Now()
						decayCheck(sc, *outDir)
					}
				}
			}
		}()
		if ctx.Err() != nil {
			break
		}
		log.Printf("shadow stream error: %v; reconnecting in %ds", err, backoff)
		select {
		case <-ctxDone:
		case <-time.After(time.Duration(backoff) * time.Second):
		}
		if backoff < 60 {
			backoff *= 2
		}
	}
	for _, bk := range books {
		bk.out.Close()
	}
	log.Println("shadow stopped")
}

func decayCheck(sc shadowConfig, outDir string) {
	points, err := perf.ReadPoints(filepath.Join(outDir, sc.Champion+".ndjson"))
	if err != nil {
		return
	}
	if s, _, ok := perf.RollingSharpe(points, 30*24); ok && s < sc.MinSharpe30d {
		log.Printf("DECAY WARNING: champion %s rolling 30d Sharpe %.2f < pre-registered floor %.2f", sc.Champion, s, sc.MinSharpe30d)
	}
}

func runReport(sc shadowConfig, outDir string) {
	fmt.Printf("%-18s %10s %10s %10s %10s\n", "config", "30d shrp", "30d ret", "90d shrp", "90d ret")
	for _, c := range sc.Configs {
		points, err := perf.ReadPoints(filepath.Join(outDir, c.Name+".ndjson"))
		if err != nil || len(points) == 0 {
			fmt.Printf("%-18s no data yet\n", c.Name)
			continue
		}
		s30, r30, ok30 := perf.RollingSharpe(points, 30*24)
		s90, r90, ok90 := perf.RollingSharpe(points, 90*24)
		line := fmt.Sprintf("%-18s %10s %9.2f%% %10s %9.2f%%",
			c.Name, fmtSharpe(s30, ok30), r30*100, fmtSharpe(s90, ok90), r90*100)
		if c.Name == sc.Champion {
			verdict := "OK"
			if ok30 && s30 < sc.MinSharpe30d {
				verdict = fmt.Sprintf("DECAY (30d %.2f < %.2f)", s30, sc.MinSharpe30d)
			}
			if ok90 && s90 < sc.MinSharpe90d {
				verdict = fmt.Sprintf("DECAY (90d %.2f < %.2f)", s90, sc.MinSharpe90d)
			}
			line += "  <- champion: " + verdict
		}
		fmt.Println(line)
	}
}

func fmtSharpe(s float64, ok bool) string {
	if !ok {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", s)
}

type ewma struct {
	prev, variance float64
	seen           int
}

func newEWMA() *ewma { return &ewma{} }

func (e *ewma) observe(close float64) {
	if close <= 0 {
		return
	}
	if e.prev > 0 {
		r := close/e.prev - 1
		if e.seen == 0 {
			e.variance = r * r
		} else {
			e.variance = 0.97*e.variance + 0.03*r*r
		}
		e.seen++
	}
	e.prev = close
}

func (e *ewma) daily() float64 {
	if e.seen < 20 {
		return 0
	}
	return math.Sqrt(e.variance * 24)
}
