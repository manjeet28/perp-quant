package mlgate

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

// Model is a regularized logistic gate over standardized features: the
// institutional pattern is a SIMPLE meta-labeler that filters entries on an
// existing signal, never picks direction (docs/ml-llm-research.md §B).
type Model struct {
	Features  []string  `json:"features"`
	Mean      []float64 `json:"mean"`
	Std       []float64 `json:"std"`
	Weights   []float64 `json:"weights"`
	Bias      float64   `json:"bias"`
	SkipBelow float64   `json:"skip_below"`
	HalfBelow float64   `json:"half_below"`
}

func sigmoid(z float64) float64 { return 1 / (1 + math.Exp(-z)) }

// Predict returns P(trade nets positive) for a raw feature vector.
func (m *Model) Predict(x []float64) float64 {
	z := m.Bias
	for i, v := range x {
		if m.Std[i] > 0 {
			z += m.Weights[i] * (v - m.Mean[i]) / m.Std[i]
		}
	}
	return sigmoid(z)
}

// Mult maps probability to a size multiplier: skip / half / full.
// Thresholds are set once at train time from training-set percentiles.
func (m *Model) Mult(p float64) float64 {
	switch {
	case p < m.SkipBelow:
		return 0
	case p < m.HalfBelow:
		return 0.5
	default:
		return 1
	}
}

// Train fits L2-regularized logistic regression by gradient descent on
// standardized features. Deliberately no tree ensemble: at a few hundred
// entry events, a linear model is the honest capacity.
func Train(features []string, X [][]float64, y []int, l2 float64, iters int, lr float64) (*Model, error) {
	n := len(X)
	if n == 0 || n != len(y) {
		return nil, fmt.Errorf("mlgate: %d rows vs %d labels", n, len(y))
	}
	d := len(features)
	mean := make([]float64, d)
	std := make([]float64, d)
	for j := 0; j < d; j++ {
		for i := 0; i < n; i++ {
			mean[j] += X[i][j]
		}
		mean[j] /= float64(n)
		for i := 0; i < n; i++ {
			diff := X[i][j] - mean[j]
			std[j] += diff * diff
		}
		std[j] = math.Sqrt(std[j] / float64(n))
	}
	Z := make([][]float64, n)
	for i := range X {
		Z[i] = make([]float64, d)
		for j := 0; j < d; j++ {
			if std[j] > 0 {
				Z[i][j] = (X[i][j] - mean[j]) / std[j]
			}
		}
	}
	w := make([]float64, d)
	b := 0.0
	for it := 0; it < iters; it++ {
		gw := make([]float64, d)
		gb := 0.0
		for i := 0; i < n; i++ {
			z := b
			for j := 0; j < d; j++ {
				z += w[j] * Z[i][j]
			}
			err := sigmoid(z) - float64(y[i])
			for j := 0; j < d; j++ {
				gw[j] += err * Z[i][j]
			}
			gb += err
		}
		for j := 0; j < d; j++ {
			w[j] -= lr * (gw[j]/float64(n) + l2*w[j])
		}
		b -= lr * gb / float64(n)
	}
	return &Model{Features: features, Mean: mean, Std: std, Weights: w, Bias: b}, nil
}

// AUC computes the rank-order area under the ROC curve.
func AUC(probs []float64, y []int) float64 {
	pos, neg, wins := 0.0, 0.0, 0.0
	for i, pi := range probs {
		if y[i] == 1 {
			pos++
			for k, pk := range probs {
				if y[k] == 0 {
					if pi > pk {
						wins++
					} else if pi == pk {
						wins += 0.5
					}
					_ = k
				}
			}
		} else {
			neg++
		}
	}
	if pos == 0 || neg == 0 {
		return 0.5
	}
	return wins / (pos * neg)
}

func (m *Model) Save(path string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func Load(path string) (*Model, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Model
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if len(m.Weights) != len(m.Features) || len(m.Mean) != len(m.Features) || len(m.Std) != len(m.Features) {
		return nil, fmt.Errorf("mlgate: inconsistent model %s", path)
	}
	return &m, nil
}
