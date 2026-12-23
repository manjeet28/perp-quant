package engine

import (
	"context"
	"log"
	"math"
	"sync"
	"time"

	"perpquant/internal/core"
	"perpquant/internal/risk"
	"perpquant/internal/signal"
	"perpquant/internal/sizing"
)

// Executor is implemented by the backtest simulator and the live sandbox adapter.
type Executor interface {
	Position(market string) (size, entry float64)
	Equity(marks map[string]float64) float64
	Trade(ctx context.Context, market string, side core.Side, size, mark float64) error
	Flatten(ctx context.Context, market string, mark float64) error
}

type MarketConfig struct {
	ID          string
	MaxNotional float64
	Ensemble    *signal.Ensemble
	// Schedule overrides Config.Schedule for this market when non-nil.
	Schedule func(t time.Time) float64
}

type Config struct {
	RebalanceFrac    float64
	MinOrderNotional float64
	MaxGrossNotional float64
	// Schedule scales the notional cap by candle close time (0 = hold, no new
	// trades this bar); nil trades around the clock.
	Schedule func(t time.Time) float64
	// EmulateStops replays the live stop stack inside backtests: intra-bar
	// budget stops and the profit ratchet, filled at the stop price.
	EmulateStops      bool
	ProfitTriggerFrac float64
	ProfitTrailFrac   float64
	// MinStopFrac blocks new exposure when the budget-implied stop would sit
	// closer than this fraction of price: stops inside noise are paid churn.
	MinStopFrac float64
	// StopVolMult raises that floor to mult x hourly vol when the Sizer
	// reports a vol forecast (0 = off).
	StopVolMult float64
	// StopCooloff blocks re-entering a market for this long after its
	// position was stopped or closed outside the engine (0 = off).
	StopCooloff time.Duration
	// RiskWindow marks scheduled macro windows (CPI/FOMC): inside one the
	// engine flattens and refuses entries — vol doubles at these prints
	// while the direction is a coin flip.
	RiskWindow func(t time.Time) (bool, string)
	// DailyProfitFrac banks the day: once day PnL reaches this fraction of
	// starting balance, flatten and stay out until the NY day rolls (the
	// funded-account extraction policy — ends the day flat for the payout).
	DailyProfitFrac float64
	// NetExposureCap bounds the book's absolute net signed notional (one
	// crypto cluster, beta ~1): increases that worsen |net| beyond the cap
	// are blocked; reductions and exits always pass.
	NetExposureCap float64
	// BreakevenTriggerFrac/BreakevenLockFrac: once a position's profit
	// high-water reaches trigger x start, the stop locks a FIXED floor of
	// lock x start (cover the round trip); the trailing ratchet still
	// applies on top via tighter-of.
	BreakevenTriggerFrac float64
	BreakevenLockFrac    float64
	// TakeProfitFrac banks a position outright once its open profit
	// reaches this fraction of starting balance (0 = off).
	TakeProfitFrac float64
	// TradeRiskFrac caps any single position's stop budget at this
	// fraction of starting balance (0 = envelope share only).
	TradeRiskFrac float64
}

// VolProvider is optionally implemented by the Sizer to expose its daily
// vol forecast for the stop-geometry gate.
type VolProvider interface {
	DailyVol(market string) float64
}

// Sizer supplies a dynamic per-market notional cap; nil keeps static caps.
type Sizer interface {
	MaxNotional(market string) float64
}

type marketState struct {
	cfg      MarketConfig
	mark     float64
	profitHW float64
	lastSize float64
	lastStop int64
}

type Engine struct {
	mu        sync.Mutex
	cfg       Config
	markets   map[string]*marketState
	env       *risk.Envelope
	exec      Executor
	stopped   bool
	pausedDay string
	Sizer     Sizer
	Log       *log.Logger
}

func New(cfg Config, markets []MarketConfig, env *risk.Envelope, exec Executor) *Engine {
	states := make(map[string]*marketState, len(markets))
	for _, m := range markets {
		states[m.ID] = &marketState{cfg: m}
	}
	return &Engine{cfg: cfg, markets: states, env: env, exec: exec, Log: log.Default()}
}

func (e *Engine) Stopped() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stopped
}

func (e *Engine) Paused() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pausedDay != ""
}

// RiskTick re-evaluates the risk envelope between candles (the fast loop):
// refreshes equity, enforces permanent and daily stops, and returns the
// remaining server-side stop budget in dollars.
func (e *Engine) RiskTick(ctx context.Context, now time.Time) (float64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.env.Update(now, e.exec.Equity(e.marks()))
	if e.stopped {
		return 0, nil
	}
	if e.env.Breached() || e.env.MLLStopped() {
		e.stopped = true
		e.Log.Printf("risk tick: permanent stop (mll room %.2f)", e.env.MLLRoom())
		return 0, e.flattenAll(ctx)
	}
	if e.pausedDay != "" && e.env.Day() == e.pausedDay {
		return 0, nil
	}
	if e.pausedDay != "" {
		e.pausedDay = ""
	}
	if e.env.DailyStopped() {
		e.pausedDay = e.env.Day()
		e.Log.Printf("risk tick: daily stop, flat until next NY day (daily room %.2f)", e.env.DailyRoom())
		return 0, e.flattenAll(ctx)
	}
	if e.cfg.RiskWindow != nil {
		if active, label := e.cfg.RiskWindow(now); active {
			if e.grossNotional() > 0 {
				e.Log.Printf("risk tick: macro window (%s), flattening", label)
				return 0, e.flattenAll(ctx)
			}
			return 0, nil
		}
	}
	if e.cfg.DailyProfitFrac > 0 && e.env.DayPnL() >= e.cfg.DailyProfitFrac*e.env.StartingBalance() {
		e.pausedDay = e.env.Day()
		e.Log.Printf("risk tick: daily profit take (+%.2f), flat until next NY day", e.env.DayPnL())
		return 0, e.flattenAll(ctx)
	}
	if e.cfg.TakeProfitFrac > 0 {
		for id, ms := range e.markets {
			if ms.mark <= 0 {
				continue
			}
			size, entry := e.exec.Position(id)
			if size == 0 {
				continue
			}
			if unreal := (ms.mark - entry) * size; unreal >= e.cfg.TakeProfitFrac*e.env.StartingBalance() {
				e.Log.Printf("take profit %s: +%.2f, banking", id, unreal)
				if err := e.exec.Flatten(ctx, id, ms.mark); err != nil {
					return e.env.StopBudget(), err
				}
			}
		}
	}
	return e.env.StopBudget(), nil
}

func (e *Engine) marks() map[string]float64 {
	out := make(map[string]float64, len(e.markets))
	for id, ms := range e.markets {
		if ms.mark > 0 {
			out[id] = ms.mark
		}
	}
	return out
}

func (e *Engine) grossNotional() float64 {
	gross := 0.0
	for id, ms := range e.markets {
		if ms.mark <= 0 {
			continue
		}
		size, _ := e.exec.Position(id)
		gross += math.Abs(size) * ms.mark
	}
	return gross
}

func (e *Engine) netNotional() float64 {
	net := 0.0
	for id, ms := range e.markets {
		if ms.mark <= 0 {
			continue
		}
		size, _ := e.exec.Position(id)
		net += size * ms.mark
	}
	return net
}

func (e *Engine) flattenAll(ctx context.Context) error {
	for id, ms := range e.markets {
		size, _ := e.exec.Position(id)
		if size == 0 || ms.mark <= 0 {
			continue
		}
		if err := e.exec.Flatten(ctx, id, ms.mark); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) emulateStops(ctx context.Context, key string, ms *marketState, c core.Candle) {
	size, entry := e.exec.Position(key)
	if size == 0 {
		ms.profitHW = 0
		return
	}
	start := e.env.StartingBalance()
	budget := e.env.StopBudget()
	if gross := e.grossNotional(); gross > 0 {
		if mine := math.Abs(size) * ms.mark; mine < gross {
			budget *= mine / gross
		}
	}
	if e.cfg.TradeRiskFrac > 0 && budget > e.cfg.TradeRiskFrac*start {
		budget = e.cfg.TradeRiskFrac * start
	}
	budgetStop := sizing.StopPrice(size, ms.mark, budget)
	lock := sizing.RatchetLock(ms.profitHW, e.cfg.ProfitTriggerFrac*start, e.cfg.ProfitTrailFrac*start)
	if e.cfg.BreakevenTriggerFrac > 0 && ms.profitHW >= e.cfg.BreakevenTriggerFrac*start {
		if be := e.cfg.BreakevenLockFrac * start; be > lock {
			lock = be
		}
	}
	stopPrice := sizing.TighterStop(size, budgetStop, sizing.LockStopPrice(size, entry, lock))
	if stopPrice > 0 {
		hit := (size > 0 && c.Low <= stopPrice) || (size < 0 && c.High >= stopPrice)
		if hit {
			if err := e.exec.Flatten(ctx, key, stopPrice); err != nil {
				e.Log.Printf("stop emulation flatten: %v", err)
			}
			ms.profitHW = 0
			ms.lastStop = c.CloseTime
			return
		}
	}
	if tp := e.cfg.TakeProfitFrac * start; e.cfg.TakeProfitFrac > 0 {
		tpPrice := entry + tp/size
		hit := (size > 0 && c.High >= tpPrice) || (size < 0 && c.Low <= tpPrice)
		if hit && tpPrice > 0 {
			if err := e.exec.Flatten(ctx, key, tpPrice); err != nil {
				e.Log.Printf("take-profit flatten: %v", err)
			}
			ms.profitHW = 0
			return
		}
	}
	fav := (c.High - entry) * size
	if size < 0 {
		fav = (entry - c.Low) * -size
	}
	if fav > ms.profitHW {
		ms.profitHW = fav
	}
}

func (e *Engine) OnCandle(ctx context.Context, c core.Candle) error {
	if !c.Final {
		return nil
	}
	key := c.Provider + "|" + c.Symbol
	ms, ok := e.markets[key]
	if !ok {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	ms.cfg.Ensemble.Update(c)
	if e.cfg.EmulateStops && !e.stopped && ms.mark > 0 && e.env.Day() != "" {
		e.emulateStops(ctx, key, ms, c)
	}
	if sz, _ := e.exec.Position(key); ms.lastSize != 0 && sz == 0 && ms.lastStop < c.OpenTime {
		// closed outside this loop (server-side stop fill, manual close)
		ms.lastStop = c.CloseTime
	}
	defer func() {
		sz, _ := e.exec.Position(key)
		ms.lastSize = sz
	}()
	ms.mark = c.Close
	marks := e.marks()
	e.env.Update(time.UnixMilli(c.CloseTime), e.exec.Equity(marks))

	if e.stopped {
		return nil
	}
	if e.env.Breached() || e.env.MLLStopped() {
		e.stopped = true
		e.Log.Printf("permanent risk stop: flattening all (mll room %.2f)", e.env.MLLRoom())
		return e.flattenAll(ctx)
	}
	if e.pausedDay != "" {
		if e.env.Day() == e.pausedDay {
			return nil
		}
		e.pausedDay = ""
	}
	if e.env.DailyStopped() {
		e.pausedDay = e.env.Day()
		e.Log.Printf("daily stop: flat until next NY day (daily room %.2f)", e.env.DailyRoom())
		return e.flattenAll(ctx)
	}
	if e.cfg.RiskWindow != nil {
		if active, label := e.cfg.RiskWindow(time.UnixMilli(c.CloseTime)); active {
			if size, _ := e.exec.Position(key); size != 0 {
				e.Log.Printf("macro window (%s): flattening %s", label, key)
				return e.exec.Flatten(ctx, key, ms.mark)
			}
			return nil
		}
	}
	if e.cfg.DailyProfitFrac > 0 && e.env.DayPnL() >= e.cfg.DailyProfitFrac*e.env.StartingBalance() {
		e.pausedDay = e.env.Day()
		if e.grossNotional() > 0 {
			e.Log.Printf("daily profit take (+%.2f): flat until next NY day", e.env.DayPnL())
			return e.flattenAll(ctx)
		}
		return nil
	}
	if !ms.cfg.Ensemble.Ready() {
		return nil
	}
	return e.rebalanceLocked(ctx, key, ms, c.CloseTime)
}

// rebalanceLocked runs the sizing gates and trades toward the ensemble
// target. Callers hold e.mu and have already applied the account guards.
// tMs is the decision time (candle close, or now for a Poke).
func (e *Engine) rebalanceLocked(ctx context.Context, key string, ms *marketState, tMs int64) error {

	maxNotional := ms.cfg.MaxNotional
	if e.Sizer != nil {
		if s := e.Sizer.MaxNotional(key); s < maxNotional {
			maxNotional = s
		}
	}
	sched := e.cfg.Schedule
	if ms.cfg.Schedule != nil {
		sched = ms.cfg.Schedule
	}
	if sched != nil {
		mult := sched(time.UnixMilli(tMs))
		if mult <= 0 {
			return nil
		}
		maxNotional *= mult
	}
	if maxNotional <= 0 {
		return nil
	}
	size, _ := e.exec.Position(key)
	current := size * ms.mark
	target := ms.cfg.Ensemble.Score() * maxNotional
	delta := target - current
	if math.Abs(delta) < e.cfg.RebalanceFrac*maxNotional || math.Abs(delta) < e.cfg.MinOrderNotional {
		return nil
	}

	increasing := math.Abs(target) > math.Abs(current)
	if increasing {
		if e.cfg.StopCooloff > 0 && ms.lastStop > 0 && tMs-ms.lastStop < e.cfg.StopCooloff.Milliseconds() {
			e.Log.Printf("blocked %s: stop cooloff (%.0fm left)", key,
				float64(e.cfg.StopCooloff.Milliseconds()-(tMs-ms.lastStop))/60000)
			return nil
		}
		minDist := e.cfg.MinStopFrac
		if e.cfg.StopVolMult > 0 {
			if vp, ok := e.Sizer.(VolProvider); ok {
				if dv := vp.DailyVol(key); dv > 0 {
					if d := e.cfg.StopVolMult * dv / math.Sqrt(24); d > minDist {
						minDist = d
					}
				}
			}
		}
		if minDist > 0 {
			postGross := e.grossNotional() - math.Abs(current) + math.Abs(target)
			if postGross > 0 && e.env.StopBudget()/postGross < minDist {
				e.Log.Printf("blocked %s %.2f: stop inside noise (budget %.0f / gross %.0f = %.4f < %.4f)",
					key, math.Abs(delta), e.env.StopBudget(), postGross, e.env.StopBudget()/postGross, minDist)
				return nil
			}
		}
		if e.cfg.NetExposureCap > 0 {
			net := e.netNotional()
			post := net + delta
			if math.Abs(post) > e.cfg.NetExposureCap && math.Abs(post) > math.Abs(net) {
				e.Log.Printf("blocked %s %+.0f: net exposure %+.0f -> %+.0f beyond cap %.0f",
					key, delta, net, post, e.cfg.NetExposureCap)
				return nil
			}
		}
		if e.cfg.MaxGrossNotional > 0 && e.grossNotional()+math.Abs(delta) > e.cfg.MaxGrossNotional {
			e.Log.Printf("blocked %s %.2f: gross cap %.2f", key, math.Abs(delta), e.cfg.MaxGrossNotional)
			return nil
		}
		if ok, reason := e.env.CanIncrease(math.Abs(current), math.Abs(delta)); !ok {
			e.Log.Printf("blocked %s %.2f: %s", key, math.Abs(delta), reason)
			return nil
		}
	}
	side := core.Buy
	if delta < 0 {
		side = core.Sell
	}
	return e.exec.Trade(ctx, key, side, math.Abs(delta)/ms.mark, ms.mark)
}

// Poke re-evaluates one market immediately at the given mark — used when a
// discretionary bias changes between candles. Account guards apply; the
// stop stack picks the position up on the next risk tick.
func (e *Engine) Poke(ctx context.Context, market string, mark float64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	ms, ok := e.markets[market]
	if !ok || mark <= 0 {
		return nil
	}
	ms.mark = mark
	now := time.Now()
	e.env.Update(now, e.exec.Equity(e.marks()))
	if e.stopped || (e.pausedDay != "" && e.env.Day() == e.pausedDay) {
		return nil
	}
	if e.cfg.RiskWindow != nil {
		if active, _ := e.cfg.RiskWindow(now); active {
			return nil
		}
	}
	return e.rebalanceLocked(ctx, market, ms, now.UnixMilli())
}
