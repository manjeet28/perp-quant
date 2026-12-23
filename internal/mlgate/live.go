package mlgate

import "math"

// LiveGate applies a trained meta-gate at candle closes. It recomputes the
// tsm direction with the exact code used at train time, so the gate and the
// engine can never disagree about what an "entry" looks like.
type LiveGate struct {
	Model     *Model
	Threshold float64
	fs        *FeatureState
	rets      []float64
	prevClose float64
	prevTime  int64
	lookback  int
}

func NewLiveGate(model *Model, tsmN int, threshold float64) *LiveGate {
	return &LiveGate{Model: model, Threshold: threshold, fs: NewFeatureState(), lookback: tsmN}
}

func (g *LiveGate) PushFunding(tMs int64, rate float64) { g.fs.PushFunding(tMs, rate) }

// OnClose ingests a final candle close and returns the size multiplier to
// apply to NEW entries this bar, with the probability and signal direction
// for logging. mult is 1 whenever the gate has no opinion (warming up, no
// signal, or feature failure) — the gate can only shrink, never block exits.
func (g *LiveGate) OnClose(closeTimeMs int64, close float64) (mult, prob, dir float64) {
	mult = 1
	if close <= 0 || closeTimeMs <= g.prevTime {
		return
	}
	g.prevTime = closeTimeMs
	if g.prevClose > 0 {
		g.rets = append(g.rets, math.Log(close/g.prevClose))
		if len(g.rets) > g.lookback {
			g.rets = g.rets[1:]
		}
	}
	g.prevClose = close
	g.fs.PushClose(closeTimeMs, close)
	if len(g.rets) < g.lookback {
		return
	}
	m, sd := meanSD(g.rets)
	if sd <= 0 {
		return
	}
	t := m / (sd / math.Sqrt(float64(len(g.rets))))
	if t > g.Threshold {
		dir = 1
	} else if t < -g.Threshold {
		dir = -1
	} else {
		return
	}
	x, ok := g.fs.Vector(dir)
	if !ok {
		return
	}
	prob = g.Model.Predict(x)
	return g.Model.Mult(prob), prob, dir
}
