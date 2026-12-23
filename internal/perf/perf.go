package perf

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"sort"
)

// Point is one equity observation of a live or shadow book.
type Point struct {
	T  int64   `json:"t"`
	Eq float64 `json:"eq"`
}

// ReadPoints loads a plain-NDJSON equity file, deduping and sorting by time.
func ReadPoints(path string) ([]Point, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	seen := map[int64]Point{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var p Point
		if json.Unmarshal(sc.Bytes(), &p) == nil && p.Eq > 0 {
			seen[p.T] = p
		}
	}
	out := make([]Point, 0, len(seen))
	for _, p := range seen {
		out = append(out, p)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].T < out[k].T })
	return out, nil
}

// RollingSharpe annualizes the Sharpe of hourly log returns over the last
// windowHours before the final point. ok is false when the window holds too
// few observations to mean anything.
func RollingSharpe(points []Point, windowHours int) (sharpe, netReturn float64, ok bool) {
	if len(points) < 2 {
		return 0, 0, false
	}
	end := points[len(points)-1].T
	cutoff := end - int64(windowHours)*3_600_000
	var rets []float64
	first, last := 0.0, 0.0
	prev := 0.0
	for _, p := range points {
		if p.T < cutoff {
			continue
		}
		if first == 0 {
			first = p.Eq
		}
		last = p.Eq
		if prev > 0 {
			rets = append(rets, math.Log(p.Eq/prev))
		}
		prev = p.Eq
	}
	if len(rets) < windowHours/4 || first <= 0 {
		return 0, 0, false
	}
	m, sd := meanSD(rets)
	if sd == 0 {
		return 0, last/first - 1, false
	}
	return m / sd * math.Sqrt(365*24), last/first - 1, true
}

func meanSD(xs []float64) (float64, float64) {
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
