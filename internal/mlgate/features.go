package mlgate

import (
	"math"
	"time"
)

// FeatureNames is the pre-registered v1 feature set. Changing it is a new
// trial: retrain, re-report CV, bump the model file.
var FeatureNames = []string{
	"abs_t", "ret24_dir", "ret168_dir", "vol_ratio", "daily_vol",
	"fund_dir", "fundz_dir", "dfund_dir", "hour_sin", "hour_cos", "weekend",
}

const lookback = 169 // closes needed for 168 hourly returns

// FeatureState builds the meta-gate feature vector from hourly closes and
// funding prints. The same code path feeds training and the live loop.
type FeatureState struct {
	closes  []float64
	times   []int64
	funding []float64
	ftimes  []int64
}

func NewFeatureState() *FeatureState { return &FeatureState{} }

func (f *FeatureState) PushClose(closeTimeMs int64, close float64) {
	if close <= 0 {
		return
	}
	if n := len(f.times); n > 0 && closeTimeMs <= f.times[n-1] {
		return
	}
	f.closes = append(f.closes, close)
	f.times = append(f.times, closeTimeMs)
	if len(f.closes) > lookback {
		f.closes = f.closes[1:]
		f.times = f.times[1:]
	}
}

func (f *FeatureState) PushFunding(tMs int64, rate float64) {
	if n := len(f.ftimes); n > 0 && tMs <= f.ftimes[n-1] {
		return
	}
	f.funding = append(f.funding, rate)
	f.ftimes = append(f.ftimes, tMs)
	if len(f.funding) > 90 { // ~30 days of 8h prints
		f.funding = f.funding[1:]
		f.ftimes = f.ftimes[1:]
	}
}

func (f *FeatureState) Ready() bool { return len(f.closes) == lookback }

// Vector returns the feature vector for a prospective entry in direction dir
// (+1 long, -1 short) at the latest pushed close.
func (f *FeatureState) Vector(dir float64) ([]float64, bool) {
	if !f.Ready() || dir == 0 {
		return nil, false
	}
	n := len(f.closes)
	rets := make([]float64, n-1)
	for i := 1; i < n; i++ {
		rets[i-1] = math.Log(f.closes[i] / f.closes[i-1])
	}
	mean, sd := meanSD(rets)
	absT := 0.0
	if sd > 0 {
		absT = math.Abs(mean / (sd / math.Sqrt(float64(len(rets)))))
	}
	ret24 := f.closes[n-1]/f.closes[n-25] - 1
	ret168 := f.closes[n-1]/f.closes[0] - 1
	_, sd24 := meanSD(rets[len(rets)-24:])
	volRatio := 0.0
	if sd > 0 {
		volRatio = sd24 / sd
	}
	dailyVol := sd24 * math.Sqrt(24)

	fund, fundZ, dFund := 0.0, 0.0, 0.0
	if len(f.funding) > 0 {
		fund = f.funding[len(f.funding)-1]
		if len(f.funding) >= 30 {
			fm, fsd := meanSD(f.funding)
			if fsd > 0 {
				fundZ = (fund - fm) / fsd
			}
		}
		if len(f.funding) >= 4 {
			dFund = fund - f.funding[len(f.funding)-4]
		}
	}

	t := time.UnixMilli(f.times[n-1]).UTC()
	hour := float64(t.Hour())
	weekend := 0.0
	if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
		weekend = 1
	}
	return []float64{
		absT, ret24 * dir, ret168 * dir, volRatio, dailyVol,
		fund * dir, fundZ * dir, dFund * dir,
		math.Sin(2 * math.Pi * hour / 24), math.Cos(2 * math.Pi * hour / 24), weekend,
	}, true
}

func meanSD(xs []float64) (float64, float64) {
	if len(xs) < 2 {
		return 0, 0
	}
	m := 0.0
	for _, x := range xs {
		m += x
	}
	m /= float64(len(xs))
	v := 0.0
	for _, x := range xs {
		v += (x - m) * (x - m)
	}
	return m, math.Sqrt(v / float64(len(xs)-1))
}
