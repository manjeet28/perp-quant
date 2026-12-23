package vol

import (
	"fmt"
	"math"
	"sort"
	"time"

	"perpquant/internal/core"
)

type RVPoint struct {
	Day int64
	Vol float64
}

// DailyRV builds a daily realized-vol series (sqrt of summed squared
// intraday returns) from intraday candles, UTC day boundaries.
func DailyRV(candles []core.Candle, minBars int) []RVPoint {
	type acc struct {
		sumSq float64
		bars  int
	}
	days := map[int64]*acc{}
	var prevClose float64
	for _, c := range candles {
		if prevClose > 0 && c.Close > 0 {
			r := c.Close/prevClose - 1
			day := time.UnixMilli(c.CloseTime).UTC().Truncate(24 * time.Hour).UnixMilli()
			a, ok := days[day]
			if !ok {
				a = &acc{}
				days[day] = a
			}
			a.sumSq += r * r
			a.bars++
		}
		prevClose = c.Close
	}
	out := make([]RVPoint, 0, len(days))
	for day, a := range days {
		if a.bars < minBars {
			continue
		}
		out = append(out, RVPoint{Day: day, Vol: math.Sqrt(a.sumSq)})
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Day < out[k].Day })
	return out
}

// HARModel forecasts next-day vol from daily, weekly, and monthly averages (Corsi HAR-RV).
type HARModel struct {
	B0, Bd, Bw, Bm float64
	N              int
}

const (
	harWeek  = 5
	harMonth = 22
)

func FitHAR(vols []float64) (HARModel, error) {
	if len(vols) < harMonth+10 {
		return HARModel{}, fmt.Errorf("har: need at least %d observations, got %d", harMonth+10, len(vols))
	}
	var xtx [4][4]float64
	var xty [4]float64
	n := 0
	for t := harMonth - 1; t < len(vols)-1; t++ {
		row := [4]float64{1, vols[t], mean(vols[t-harWeek+1 : t+1]), mean(vols[t-harMonth+1 : t+1])}
		y := vols[t+1]
		for i := 0; i < 4; i++ {
			for k := 0; k < 4; k++ {
				xtx[i][k] += row[i] * row[k]
			}
			xty[i] += row[i] * y
		}
		n++
	}
	beta, err := solve4(xtx, xty)
	if err != nil {
		return HARModel{}, err
	}
	return HARModel{B0: beta[0], Bd: beta[1], Bw: beta[2], Bm: beta[3], N: n}, nil
}

// Forecast returns the next-day vol given the trailing daily-vol series.
func (m HARModel) Forecast(vols []float64) float64 {
	if len(vols) < harMonth {
		return 0
	}
	t := len(vols) - 1
	f := m.B0 + m.Bd*vols[t] + m.Bw*mean(vols[t-harWeek+1:t+1]) + m.Bm*mean(vols[t-harMonth+1:t+1])
	if f < 0 {
		return 0
	}
	return f
}

func mean(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

func solve4(a [4][4]float64, b [4]float64) ([4]float64, error) {
	for col := 0; col < 4; col++ {
		pivot := col
		for r := col + 1; r < 4; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[pivot][col]) {
				pivot = r
			}
		}
		if math.Abs(a[pivot][col]) < 1e-12 {
			return [4]float64{}, fmt.Errorf("har: singular design matrix")
		}
		a[col], a[pivot] = a[pivot], a[col]
		b[col], b[pivot] = b[pivot], b[col]
		for r := col + 1; r < 4; r++ {
			f := a[r][col] / a[col][col]
			for k := col; k < 4; k++ {
				a[r][k] -= f * a[col][k]
			}
			b[r] -= f * b[col]
		}
	}
	var x [4]float64
	for r := 3; r >= 0; r-- {
		x[r] = b[r]
		for k := r + 1; k < 4; k++ {
			x[r] -= a[r][k] * x[k]
		}
		x[r] /= a[r][r]
	}
	return x, nil
}

// EWMA tracks bar-return vol online; Daily() rescales it to a daily figure.
type EWMA struct {
	lambda     float64
	variance   float64
	barsPerDay float64
	seen       int
}

func NewEWMA(lambda, barsPerDay float64) *EWMA {
	return &EWMA{lambda: lambda, barsPerDay: barsPerDay}
}

func (e *EWMA) Update(barReturn float64) {
	sq := barReturn * barReturn
	if e.seen == 0 {
		e.variance = sq
	} else {
		e.variance = e.lambda*e.variance + (1-e.lambda)*sq
	}
	e.seen++
}

func (e *EWMA) Ready() bool { return e.seen >= 20 }

func (e *EWMA) Daily() float64 {
	return math.Sqrt(e.variance * e.barsPerDay)
}
