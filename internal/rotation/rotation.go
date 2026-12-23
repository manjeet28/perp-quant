package rotation

import (
	"sync"
	"time"

	"perpquant/internal/core"
)

// Ranker scores markets cross-sectionally by trailing return: the current
// top-N score 1 (long-only), everything else 0. Optionally active only on
// UTC weekends and only for markets whose trailing return is positive.
// Long-only by design: liquid alts continue, they don't mean-revert weekly
// (docs/altcoin-research.md §A3).
type Ranker struct {
	mu              sync.Mutex
	lookback        int
	topN            int
	weekendOnly     bool
	requirePositive bool
	regimeOff       bool
	hist            map[string]*ring
}

type Config struct {
	LookbackBars    int
	TopN            int
	WeekendOnly     bool
	RequirePositive bool
}

func New(cfg Config) *Ranker {
	return &Ranker{
		lookback:        cfg.LookbackBars,
		topN:            cfg.TopN,
		weekendOnly:     cfg.WeekendOnly,
		requirePositive: cfg.RequirePositive,
		hist:            map[string]*ring{},
	}
}

type ring struct {
	buf      []float64
	n, next  int
	lastOpen int64
}

func (r *Ranker) Observe(c core.Candle) {
	if !c.Final || c.Close <= 0 {
		return
	}
	key := c.Provider + "|" + c.Symbol
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.hist[key]
	if !ok {
		h = &ring{buf: make([]float64, r.lookback+1), lastOpen: -1}
		r.hist[key] = h
	}
	if c.OpenTime <= h.lastOpen {
		return
	}
	h.lastOpen = c.OpenTime
	h.buf[h.next] = c.Close
	h.next = (h.next + 1) % len(h.buf)
	if h.n < len(h.buf) {
		h.n++
	}
}

func (h *ring) trailingReturn() (float64, bool) {
	if h.n < len(h.buf) {
		return 0, false
	}
	newest := h.buf[(h.next-1+len(h.buf))%len(h.buf)]
	oldest := h.buf[h.next]
	if oldest <= 0 {
		return 0, false
	}
	return newest/oldest - 1, true
}

func (r *Ranker) Ready(market string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.hist[market]
	if !ok {
		return false
	}
	_, ready := h.trailingReturn()
	return ready
}

// SetRegimeOK gates the whole sleeve externally: the weekend alt edge is a
// BTC-uptrend phenomenon (+1.24%/day t=3.46 when the primary signal is long
// vs -0.18%/flat, +0.42% t=1.3/short on 2020-2026 weekends).
func (r *Ranker) SetRegimeOK(ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.regimeOff = !ok
}

// Score returns 1 when the market is currently in the top-N by trailing
// return (and the sleeve is active at time t), else 0.
func (r *Ranker) Score(market string, t time.Time) float64 {
	if r.weekendOnly {
		if wd := t.UTC().Weekday(); wd != time.Saturday && wd != time.Sunday {
			return 0
		}
	}
	r.mu.Lock()
	off := r.regimeOff
	r.mu.Unlock()
	if off {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.hist[market]
	if !ok {
		return 0
	}
	mine, ready := h.trailingReturn()
	if !ready {
		return 0
	}
	if r.requirePositive && mine <= 0 {
		return 0
	}
	better := 0
	for key, other := range r.hist {
		if key == market {
			continue
		}
		ret, ok := other.trailingReturn()
		if ok && ret > mine {
			better++
		}
	}
	if better < r.topN {
		return 1
	}
	return 0
}

// Member adapts one market's view of the shared Ranker to signal.Signal.
type Member struct {
	R      *Ranker
	Market string
	last   time.Time
}

func (m *Member) Name() string { return "rot" }

func (m *Member) Update(c core.Candle) {
	if !c.Final {
		return
	}
	m.R.Observe(c)
	if key := c.Provider + "|" + c.Symbol; key == m.Market {
		m.last = time.UnixMilli(c.CloseTime)
	}
}

func (m *Member) Score() float64 {
	if m.last.IsZero() {
		return 0
	}
	return m.R.Score(m.Market, m.last)
}

func (m *Member) Ready() bool { return m.R.Ready(m.Market) }
