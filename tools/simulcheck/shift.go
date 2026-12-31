package main

import (
	"math/bits"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// (A+256U)(B+512V) = AB + 256*(2AV+UB) + 2^17 UV.
// Only AB and UV are requested. The middle digit may wrap. The input
// and support checks use row/column counts from ternary matrices.
type route uint8

const (
	ordinary route = iota
	direct
	checked
)

func shiftRoute(a, u, b, v int) route {
	if min(a, u, b, v) < 0 {
		panic("negative support")
	}
	// Bound each contribution before multiplying. A longer inner
	// dimension is fine when the relevant overlaps remain small.
	l, x, y, h := min(a, b), min(a, v), min(u, b), min(u, v)
	if l >= 128 || x > 191 || y > 383 || h > 128 {
		return ordinary
	}
	t := 2*x + y
	if t > 383 || l+256*t+(1<<17)*h > 1<<24 {
		return ordinary
	}
	if t < 256 {
		return direct
	}
	return checked
}

// After adding 128, the low byte lies in [1,255]. Rounding the
// remaining signed integer to the nearest multiple of 2^17 yields
// the high product whenever the middle coefficient is in [-256,255].
func readDirect(lo, hi []int32, p []float32) {
	lo, hi = lo[:len(p)], hi[:len(p)]
	for i, v := range p {
		z := int32(v) + 128
		lo[i], hi[i] = (z&255)-128, (z+65536)>>17
	}
}

// For |t|<=383 a harmful carry requires t mod 512 in [129,383].
// This one-bit check includes residue 128 too, which is harmless.
// Recompute only the high dot, from U and V, when the bit is set.
func readChecked(lo, hi []int32, p []float32, u, v []signs, n int) int {
	lo, hi = lo[:len(p)], hi[:len(p)]
	repairs := 0
	for i, x := range p {
		z := int32(x) + 128
		lo[i], hi[i] = (z&255)-128, (z+65536)>>17
		if (z+32768)&65536 != 0 {
			hi[i] = exactDot(u[i/n], v[i%n])
			repairs++
		}
	}
	return repairs
}

func exactDot(a, b signs) int32 {
	p, q := a.present[0]&b.present[0], a.present[1]&b.present[1]
	mismatch := bits.OnesCount64((a.neg[0]^b.neg[0])&p) + bits.OnesCount64((a.neg[1]^b.neg[1])&q)
	return int32(bits.OnesCount64(p) + bits.OnesCount64(q) - 2*mismatch)
}

type shiftPair struct {
	route       route
	left, right []float32
	u, v        []signs
}

func shiftPlans(a *operand, b [benchpair.Changes]*operand, n int) (plans [benchpair.Changes][count / 2]shiftPair) {
	for h := range plans[0] {
		i := 2 * h
		var left []float32
		r, s := support(a.raw[i], n), support(a.raw[i+1], n)
		for j, w := range b {
			mode := shiftRoute(r, s, support(w.contiguous[i], n), support(w.contiguous[i+1], n))
			if mode == ordinary {
				continue
			}
			if left == nil {
				left = join(a.raw[i], a.raw[i+1], 256)
			}
			p := shiftPair{route: mode, left: left, right: join(w.raw[i], w.raw[i+1], 512)}
			if mode == checked {
				p.u, p.v = a.signs[i+1], w.signs[i+1]
			}
			plans[j][h] = p
		}
	}
	return
}

func (p *shiftPair) product(lo, hi []int32, tmp []float32, n int) int {
	single.SGEMM(tmp, p.left, p.right, n, n, n, n)
	if p.route == direct {
		readDirect(lo, hi, tmp)
		return 0
	}
	return readChecked(lo, hi, tmp, p.u, p.v, n)
}

func addShift(add func(string, func(int)), n int, a *operand, b [benchpair.Changes]*operand, y answers, tmp []float32, one func(int, int)) {
	plans := shiftPlans(a, b, n)
	add("shift", func(j int) {
		for h := range plans[j] {
			p := &plans[j][h]
			if p.route == ordinary {
				one(j, 2*h)
				one(j, 2*h+1)
				continue
			}
			p.product(y[2*h], y[2*h+1], tmp, n)
		}
	})
}
