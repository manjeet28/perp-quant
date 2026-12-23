package main

import (
	"context"
	"log"

	"time"

	"perpquant/internal/calendar"
	"perpquant/internal/fp"
	"perpquant/internal/risk"
)

// stewardCfg: protection-only mode. The trader makes every entry; the
// steward adopts whatever positions exist and wraps them in the full risk
// stack — server stops with budget sharing, breakeven lock, ratchet,
// optional take-profit, calendar windows, daily-loss/MLL guards, and the
// daily profit take. It never opens or increases a position.
type stewardCfg struct {
	every      time.Duration
	takeProfit float64
	tradeRisk  float64
	dailyTake  float64
	dry        bool
}

func stewardLoop(ctx context.Context, api *fp.Client, exec *liveExec, env *risk.Envelope, cal *calendar.Windows, sc stewardCfg) {
	log.Printf("STEWARD armed: every %s, entries=never, stops+ratchet+breakeven on every open position (dry=%v)", sc.every, sc.dry)
	ticker := time.NewTicker(sc.every)
	defer ticker.Stop()
	lastTakeDay, lastWindowLabel, dailyStopDay := "", "", ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		tctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		now := time.Now()
		equity := exec.Equity(nil)
		env.Update(now, equity)

		positions, err := api.ListPositions(tctx, exec.accountID, "open")
		if err != nil {
			log.Printf("steward positions: %v", err)
			cancel()
			continue
		}
		exec.adopt(positions)
		exec.syncFromPositions(positions)

		flattenAll := func(reason string) {
			for _, p := range positions {
				quote, qerr := api.GetQuote(tctx, p.MarketID, "", 0)
				if qerr != nil {
					log.Printf("steward %s quote: %v", p.MarketID, qerr)
					continue
				}
				if sc.dry {
					log.Printf("DRY steward flatten %s (%s)", p.MarketID, reason)
					continue
				}
				if _, cerr := api.ClosePosition(tctx, p.ID, 0, quote.Mid, "", ""); cerr != nil {
					log.Printf("steward flatten %s: %v", p.MarketID, cerr)
				} else {
					log.Printf("steward flatten %s (%s)", p.MarketID, reason)
				}
			}
		}

		switch {
		case env.Breached() || env.MLLStopped():
			if len(positions) > 0 {
				log.Printf("STEWARD: hard floor guard (mll room %.2f) — flattening everything", env.MLLRoom())
				flattenAll("hard floor")
			}
			cancel()
			continue
		case env.DailyStopped():
			if dailyStopDay != env.Day() {
				dailyStopDay = env.Day()
				log.Printf("STEWARD: daily loss guard (room %.2f) — flattening; protection resumes, no re-flatten today", env.DailyRoom())
				flattenAll("daily loss guard")
			}
			cancel()
			continue
		}
		if cal != nil {
			if active, label := cal.Active(now); active {
				if len(positions) > 0 {
					if lastWindowLabel != label {
						lastWindowLabel = label
						log.Printf("STEWARD: macro window (%s) — flattening", label)
					}
					flattenAll("macro window: " + label)
				}
				cancel()
				continue
			}
			lastWindowLabel = ""
		}
		if sc.dailyTake > 0 && env.DayPnL() >= sc.dailyTake*exec.startBalance && lastTakeDay != env.Day() {
			lastTakeDay = env.Day()
			log.Printf("STEWARD: daily take (+%.2f) — banking the day flat", env.DayPnL())
			flattenAll("daily profit take")
			cancel()
			continue
		}

		budget := env.StopBudget()
		type openPos struct {
			pos fp.Position
			mid float64
		}
		var open []openPos
		gross, failed := 0.0, false
		for _, p := range positions {
			quote, qerr := api.GetQuote(tctx, p.MarketID, "", 0)
			if qerr != nil {
				log.Printf("steward quote %s: %v", p.MarketID, qerr)
				failed = true
				break
			}
			open = append(open, openPos{pos: p, mid: quote.Mid})
			gross += p.Size * quote.Mid
		}
		if failed || gross <= 0 {
			cancel()
			continue
		}
		for _, o := range open {
			signed := o.pos.Size
			if o.pos.Side == "short" {
				signed = -signed
			}
			if sc.takeProfit > 0 {
				if unreal := (o.mid - o.pos.EntryPrice) * signed; unreal >= sc.takeProfit*exec.startBalance {
					if sc.dry {
						log.Printf("DRY steward take-profit %s +%.2f", o.pos.MarketID, unreal)
						continue
					}
					if _, cerr := api.ClosePosition(tctx, o.pos.ID, 0, o.mid, "", ""); cerr == nil {
						log.Printf("steward take-profit %s: +%.2f banked", o.pos.MarketID, unreal)
						continue
					}
				}
			}
			b := budget * (o.pos.Size * o.mid / gross)
			if sc.tradeRisk > 0 && b > sc.tradeRisk*exec.startBalance {
				b = sc.tradeRisk * exec.startBalance
			}
			if err := exec.MaintainStopFor(tctx, o.pos, o.mid, b); err != nil {
				log.Printf("steward stop %s: %v", o.pos.MarketID, err)
			}
		}
		cancel()
	}
}

// adopt ensures a state exists for every market the trader has opened, so
// sync and stop maintenance cover positions the config never mentioned.
func (l *liveExec) adopt(positions []fp.Position) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range positions {
		l.state(p.MarketID)
	}
}
