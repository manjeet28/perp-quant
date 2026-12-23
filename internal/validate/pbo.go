package validate

import (
	"fmt"
	"math"
	"sort"
)

// BlockSums splits a return series into `blocks` equal chunks and sums each.
func BlockSums(returns []float64, blocks int) []float64 {
	if blocks <= 0 || len(returns) < blocks {
		return nil
	}
	size := len(returns) / blocks
	out := make([]float64, blocks)
	for b := 0; b < blocks; b++ {
		for i := b * size; i < (b+1)*size; i++ {
			out[b] += returns[i]
		}
	}
	return out
}

type PBOResult struct {
	PBO         float64
	Combos      int
	MeanLogit   float64
	MedianLogit float64
}

// PBO runs CSCV (Bailey et al.): matrix rows are configs, columns are block
// performances. For every split of blocks into two halves, the in-sample best
// config's out-of-sample relative rank is recorded; PBO is the fraction of
// splits where it falls at or below the median.
func PBO(matrix [][]float64) (PBOResult, error) {
	n := len(matrix)
	if n < 2 {
		return PBOResult{}, fmt.Errorf("pbo: need at least 2 configs, got %d", n)
	}
	blocks := len(matrix[0])
	if blocks < 4 || blocks%2 != 0 {
		return PBOResult{}, fmt.Errorf("pbo: need an even block count >= 4, got %d", blocks)
	}
	for i := range matrix {
		if len(matrix[i]) != blocks {
			return PBOResult{}, fmt.Errorf("pbo: ragged matrix at row %d", i)
		}
	}
	var logits []float64
	below := 0
	combos := 0
	forEachHalf(blocks, func(isBlocks []int) {
		combos++
		inIS := make([]bool, blocks)
		for _, b := range isBlocks {
			inIS[b] = true
		}
		bestIdx, bestIS := 0, math.Inf(-1)
		oos := make([]float64, n)
		for cfg := 0; cfg < n; cfg++ {
			var is, os float64
			for b := 0; b < blocks; b++ {
				if inIS[b] {
					is += matrix[cfg][b]
				} else {
					os += matrix[cfg][b]
				}
			}
			oos[cfg] = os
			if is > bestIS {
				bestIS, bestIdx = is, cfg
			}
		}
		rank := 0
		for cfg := 0; cfg < n; cfg++ {
			if oos[cfg] <= oos[bestIdx] {
				rank++
			}
		}
		omega := float64(rank) / float64(n+1)
		if omega <= 0.5 {
			below++
		}
		logits = append(logits, math.Log(omega/(1-omega)))
	})
	sort.Float64s(logits)
	mean := 0.0
	for _, l := range logits {
		mean += l
	}
	mean /= float64(len(logits))
	return PBOResult{
		PBO:         float64(below) / float64(combos),
		Combos:      combos,
		MeanLogit:   mean,
		MedianLogit: logits[len(logits)/2],
	}, nil
}

func forEachHalf(blocks int, fn func(isBlocks []int)) {
	half := blocks / 2
	idx := make([]int, half)
	var rec func(start, depth int)
	rec = func(start, depth int) {
		if depth == half {
			fn(idx)
			return
		}
		for i := start; i < blocks; i++ {
			idx[depth] = i
			rec(i+1, depth+1)
		}
	}
	rec(0, 0)
}
