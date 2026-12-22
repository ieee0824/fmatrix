// Package blockquant selects shared interval boundaries and independent
// per-row scales for a signed four-bit matrix. Quantization is explicit.
// A compressed operator is obtained from Plan.Pack.
package blockquant

import (
	"math"
	"slices"
)

// Fit controls how each row's scale is chosen within a segment.
type Fit uint8

const (
	// MaxAbs divides the peak absolute value by seven, with FP32
	// division and ties-to-even rounding of the digits.
	MaxAbs Fit = iota
	// LeastSquares searches the assignments of the symmetric codebook
	// {-7,...,7} using FP64 sufficient statistics and FP32 scales.
	LeastSquares
	// Chord bounds whole intervals of scales by linear interpolation
	// of gain/scale. Its objective is the same as LeastSquares.
	Chord
)

func digit(v, scale float32, fit Fit) int8 {
	if scale == 0 {
		return 0
	}
	z := float64(v) / float64(scale)
	if fit == MaxAbs {
		z = float64(v / scale)
	}
	return int8(max(-7, min(7, math.RoundToEven(z))))
}

func cost(x []float32, s float32, fit Fit) float64 {
	var sum float64
	for _, v := range x {
		d := float64(v) - float64(s)*float64(digit(v, s, fit))
		sum += d * d
	}
	return sum
}

func fitScale(x []float32, fit Fit, work []float32) (float32, float64) {
	return fitWithSums(x, fit, work, nil)
}

func fitWithSums(x []float32, fit Fit, work []float32, sums []float64) (float32, float64) {
	peak := float32(0)
	for _, v := range x {
		peak = max(peak, v, -v)
	}
	if peak == 0 {
		return 0, 0
	}
	s := max(peak/7, math.SmallestNonzeroFloat32)
	best := cost(x, s, fit)
	if fit == MaxAbs || best == 0 {
		return s, best
	}
	a := work[:0]
	for _, v := range x {
		if v != 0 {
			a = append(a, max(v, -v))
		}
	}
	slices.Sort(a)
	var candidate float32
	if fit == Chord {
		if len(sums) < len(a)+1 {
			sums = make([]float64, len(a)+1)
		}
		candidate = chord(a, sums)
	} else {
		candidate = sweep(a)
	}
	// Compare residuals directly at the winner and the ordinary peak
	// scale. A nearly exact fit can lose precision when ranked by gain.
	if e := cost(x, candidate, fit); e < best {
		return candidate, e
	}
	return s, best
}

// Each of the seven sorted event lists contains x/(2*d+1) for
// d=0..6. The common factor of two is omitted. Compare products
// exactly in FP64 for FP32 x. Index 7 is an empty sentinel.
type tournament struct {
	head [8]float64
	tree [16]int
}

func (q *tournament) update(node int) {
	a, b := q.tree[node*2], q.tree[node*2+1]
	if q.head[b]*float64(2*a+1) > q.head[a]*float64(2*b+1) {
		a = b
	}
	q.tree[node] = a
}

// This is the scaled-codebook sweep specialized to symmetric INT4.
// A change from d to d+1 adds x to the cross term P and 2*d+1
// to the squared code norm Q. For fixed digits the best nonnegative
// FP32 scale is the closest representable value to P/Q. We can
// evaluate this feasible assignment even outside its rounding region.
func sweep(x []float32) float32 {
	var heap tournament
	var pos [7]int
	for d := range 8 {
		heap.tree[8+d] = d
		if d < 7 {
			pos[d] = len(x)
			heap.head[d] = float64(x[len(x)-1])
		}
	}
	for j := 7; j > 0; j-- {
		heap.update(j)
	}
	var p, q, gain float64
	var best float32
	for {
		d := heap.tree[1]
		v := heap.head[d]
		if v == 0 {
			break
		}
		i := pos[d] - 1
		for i > 0 && x[i-1] == float32(v) {
			i--
		}
		count := float64(pos[d] - i)
		pos[d] = i
		p += v * count
		q += float64(2*d+1) * count
		// P^2/Q is the upper bound for this assignment with an
		// unconstrained real scale. Avoid a division if it cannot win.
		if p*p > gain*q {
			s := float64(float32(min(p/q, math.MaxFloat32)))
			if g := s * (2*p - s*q); g > gain {
				gain, best = g, float32(s)
			}
		}
		if i == 0 {
			heap.head[d] = 0
		} else {
			heap.head[d] = float64(x[i-1])
		}
		n := (d + 8) / 2
		heap.update(n)
		heap.update(n / 2)
		heap.update(1)
	}
	return best
}
