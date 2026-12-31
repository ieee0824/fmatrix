package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var pairCases = []struct {
	name        string
	n, rowCount int
}{
	{"six-96", 96, 0},
	{"six-128", 128, 0},
	{"cap63-128", 128, 63},
	{"full-128", 128, 128},
}

// Max row support. On transposed right operands this is max column support.
func support(v []int8, n int) int {
	peak := 0
	for i := range n {
		k := 0
		for _, x := range v[i*n:][:n] {
			if x != 0 {
				k++
			}
		}
		peak = max(peak, k)
	}
	return peak
}

// For (A+dU)(B+dV), bound the absolute sums of terms at each power
// for ANY partial dot product. Powers zero and one must not carry.
// All integers through 2^24 must be representable in the accumulator.
// A zero radix requires two ordinary calls instead.
func pairBase(a, u, b, v int) int {
	if min(a, u, b, v) < 0 || max(a, u, b, v) > 128 {
		panic("support outside 0..128")
	}
	l, m, h := min(a, b), min(a, v)+min(u, b), min(u, v)
	for _, d := range [...]int{512, 401} {
		if 2*max(l, m) < d && l+d*m+d*d*h <= 1<<24 {
			return d
		}
	}
	return 0
}

func join(x, y []int8, d int) []float32 {
	p := make([]float32, len(x))
	for j, a := range x {
		p[j] = float32(int(a) + d*int(y[j]))
	}
	return p
}

// Bias all three coefficients to be nonnegative. Only the first two
// need to fit one digit each. Add the bias AFTER converting to int32.
func separate(lo, hi []int32, x []float32, d int) {
	switch d {
	case 512:
		for i, v := range x {
			z := uint32(int32(v) + 256 + 256*512 + 128*512*512)
			lo[i], hi[i] = int32(z&511)-256, int32(z>>18)-128
		}
	case 401:
		for i, v := range x {
			z := uint32(int32(v) + 200 + 200*401 + 128*401*401)
			lo[i], hi[i] = int32(z%401)-200, int32(z/(401*401))-128
		}
	default:
		panic("unsupported radix")
	}
}

type fpPair struct {
	d           int
	left, right []float32
}

// Cache a left representation once per base and pair, even if the
// selected base differs from one right operand to the next.
func pairPlans(a *operand, b [benchpair.Changes]*operand, n int) (plans [benchpair.Changes][count / 2]fpPair) {
	for h := range plans[0] {
		i := 2 * h
		left := map[int][]float32{}
		r, s := support(a.raw[i], n), support(a.raw[i+1], n)
		for j, w := range b {
			d := pairBase(r, s, support(w.contiguous[i], n), support(w.contiguous[i+1], n))
			if d == 0 {
				continue
			}
			if left[d] == nil {
				left[d] = join(a.raw[i], a.raw[i+1], d)
			}
			plans[j][h] = fpPair{d, left[d], join(w.raw[i], w.raw[i+1], d)}
		}
	}
	return
}

func addPairs(add func(string, func(int)), n int, a *operand, b [benchpair.Changes]*operand, y answers, layout bool) {
	if single.SGEMM == nil {
		panic("-fp-pairs needs -tags accelerate on macOS with cgo")
	}
	plans := pairPlans(a, b, n)
	tmp := make([]float32, n*n)
	one := func(j, h int) {
		single.SGEMM(tmp, a.fp[h], b[j].fp[h], n, n, n, n)
		for i, v := range tmp {
			y[h][i] = int32(v)
		}
	}
	add("dense", func(j int) {
		for h := range count {
			one(j, h)
		}
	})
	add("paired", func(j int) {
		for h, p := range plans[j] {
			if p.d == 0 {
				one(j, 2*h)
				one(j, 2*h+1)
				continue
			}
			single.SGEMM(tmp, p.left, p.right, n, n, n, n)
			separate(y[2*h], y[2*h+1], tmp, p.d)
		}
	})
	if layout {
		addShift(add, n, a, b, y, tmp, one)
	}
}
