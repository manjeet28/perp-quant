package sizing

import (
	"math"
	"sync"

	"perpquant/internal/risk"
)

type Config struct {
	CushionMult   float64
	VolBudgetFrac float64
	MaxNotional   float64
	// DailyVolTarget (fraction of starting balance, e.g. 0.03 = 3%/day) switches
	// to eval-speedrun sizing: notional = target$ / market vol, still capped by
	// the cushion and MaxNotional so the barrier guarantees survive.
	DailyVolTarget float64
}

// Controller sets per-market notional caps from the risk cushion and a
// daily-vol forecast: exposure shrinks toward zero as either floor nears
// (Grossman-Zhou / Hsieh-Barmish), and is scaled so one daily sigma spends
// only VolBudgetFrac of the cushion (vol targeting).
type Controller struct {
	cfg     Config
	env     *risk.Envelope
	mu      sync.Mutex
	vols    map[string]float64
	targets map[string]float64
	damps   map[string]map[string]float64
}

func NewController(cfg Config, env *risk.Envelope) *Controller {
	return &Controller{
		cfg: cfg, env: env,
		vols: map[string]float64{}, targets: map[string]float64{},
		damps: map[string]map[string]float64{},
	}
}

// SetDamp scales one market's cap by a named source (meta-gate, crowding);
// sources multiply, each clamped to [0,1]. mult >= 1 clears the source.
func (c *Controller) SetDamp(market, source string, mult float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.damps[market]
	if !ok {
		m = map[string]float64{}
		c.damps[market] = m
	}
	if mult >= 1 {
		delete(m, source)
		return
	}
	if mult < 0 {
		mult = 0
	}
	m[source] = mult
}

func (c *Controller) damp(market string) float64 {
	out := 1.0
	for _, mult := range c.damps[market] {
		out *= mult
	}
	return out
}

// SetTarget overrides DailyVolTarget for one market (0 removes the override).
func (c *Controller) SetTarget(market string, target float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if target <= 0 {
		delete(c.targets, market)
		return
	}
	c.targets[market] = target
}

// SetVol records a market's forecast daily return vol as a fraction (0.02 = 2%/day).
func (c *Controller) SetVol(market string, dailyVol float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.vols[market] = dailyVol
}

// DailyVol exposes the recorded forecast for the engine's stop-geometry gate.
func (c *Controller) DailyVol(market string) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.vols[market]
}

func (c *Controller) Cushion() float64 {
	cushion := math.Min(c.env.DailyRoom(), c.env.MLLRoom())
	if cushion < 0 {
		return 0
	}
	return cushion
}

// StopPrice places a protective stop so the position loses at most budget
// dollars from the given mark. Zero when unprotectable.
func StopPrice(signedSize, mark, budget float64) float64 {
	if signedSize == 0 || mark <= 0 || budget <= 0 {
		return 0
	}
	dist := budget / math.Abs(signedSize)
	if signedSize > 0 {
		p := mark - dist
		if p <= 0 {
			return 0
		}
		return p
	}
	return mark + dist
}

func (c *Controller) MaxNotional(market string) float64 {
	cushion := c.Cushion()
	if cushion <= 0 {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := cushion * c.cfg.CushionMult
	if v, ok := c.vols[market]; ok && v > 0 {
		byVol := c.cfg.VolBudgetFrac * cushion / v
		target := c.cfg.DailyVolTarget
		if t, ok := c.targets[market]; ok {
			target = t
		}
		if target > 0 {
			byVol = target * c.env.StartingBalance() / v
		}
		if byVol < cap {
			cap = byVol
		}
	}
	if c.cfg.MaxNotional > 0 && cap > c.cfg.MaxNotional {
		cap = c.cfg.MaxNotional
	}
	return cap * c.damp(market)
}

// RatchetLock: once open-profit high-water clears the trigger, lock
// hw - trail (so at trigger the lock is trigger-trail); never negative.
func RatchetLock(highWater, trigger, trail float64) float64 {
	if trigger <= 0 || highWater < trigger {
		return 0
	}
	lock := highWater - trail
	if lock < 0 {
		return 0
	}
	return lock
}

// LockStopPrice places the stop where closing the position still banks
// lockProfit dollars relative to the entry price.
func LockStopPrice(signedSize, entry, lockProfit float64) float64 {
	if signedSize == 0 || entry <= 0 || lockProfit <= 0 {
		return 0
	}
	dist := lockProfit / math.Abs(signedSize)
	if signedSize > 0 {
		return entry + dist
	}
	p := entry - dist
	if p <= 0 {
		return 0
	}
	return p
}

// TighterStop picks the more protective of two stop prices for the position
// direction; zero means unset.
func TighterStop(signedSize, a, b float64) float64 {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	if signedSize > 0 {
		return math.Max(a, b)
	}
	return math.Min(a, b)
}
