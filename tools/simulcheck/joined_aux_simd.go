//go:build goexperiment.simd

package main

import "simd"

func joinQuartet(x []float32, s int) simd.Float32s {
	four := simd.BroadcastFloat32s(4)
	lo := simd.LoadFloat32s(x[s:]).MulAdd(four, simd.LoadFloat32s(x))
	hi := simd.LoadFloat32s(x[3*s:]).MulAdd(four, simd.LoadFloat32s(x[2*s:]))
	return hi.MulAdd(simd.BroadcastFloat32s(16), lo)
}

func joinPair(x []float32, s int) simd.Float32s {
	return simd.LoadFloat32s(x[s:]).MulAdd(simd.BroadcastFloat32s(16), simd.LoadFloat32s(x))
}

// Match the fixed layouts in joinChoice. Evaluate x and y separately
// so that the final multiply by a is the only large intermediate.
func joinSubtotal(x []float32, h, s, count int) simd.Float32s {
	if count >= 8 {
		result := joinQuartet(x[2*h:], s).Sub(joinQuartet(x[h+4*s:], s))
		if count == 12 {
			result = result.Add(joinQuartet(x[8*s:], s))
		}
		return result
	}
	result := joinPair(x[2*h:], s)
	neg := simd.BroadcastFloat32s(-2)
	if count == 5 {
		return simd.LoadFloat32s(x[h+2*s:]).MulAdd(neg, result).Add(joinPair(x[3*s:], s))
	}
	result = joinPair(x[h+2*s:], s).MulAdd(neg, result)
	return joinPair(x[4*s:], s).MulAdd(simd.BroadcastFloat32s(3), result)
}

func (p *joinedPlan) mismatch(x, y, check []float32) bool {
	return joinedMismatch(p, x, y, check)
}

// Keep the experimental SIMD dispatcher on a standalone function.
func joinedMismatch(p *joinedPlan, x, y, check []float32) bool {
	step := simd.Float32s{}.Len()
	h, s, g := p.h, p.span, p.layout.count
	complete := h - (g-1)*s
	a := simd.BroadcastFloat32s(float32(p.v.a))
	inv := simd.BroadcastFloat32s(scaledBack)
	all := simd.BroadcastInt32s(-1)
	j := 0
	for ; j+step <= complete; j += step {
		upper := joinSubtotal(x[j:], h, s, g)
		lower := joinSubtotal(y[j:], h, s, g)
		z := lower.MulAdd(a, upper)
		raw := simd.LoadFloat32s(check[j:]).Mul(inv)
		all = all.And(z.Equal(raw).ToInt32s())
	}
	var lane [16]int32
	all.Store(lane[:])
	for i := range step {
		if lane[i] == 0 {
			return true
		}
	}
	for ; j < s; j++ {
		if !scaledFinite(check[j]) || p.layout.predict(p.v.a, h, s, j, x, y) != int64(check[j]*scaledBack) {
			return true
		}
	}
	return false
}
