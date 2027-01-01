//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { rawMethods = makeRawMethods }

// A one-sided sufficient condition for any right operand B,V.
// At K=128, stop as soon as one zero is found in each row.
// At K<=127 even a full row meets the bound.
func leftSafe(a []int8, n int) bool {
	if n < 1 || n > 128 || len(a) != n*n {
		panic("invalid shape")
	}
	if n <= 127 {
		return true
	}
rows:
	for i := range n {
		for _, v := range a[i*n:][:n] {
			if v == 0 {
				continue rows
			}
		}
		return false
	}
	return true
}

func expand(dst []float32, x []int8) {
	dst = dst[:len(x)]
	for i, v := range x {
		dst[i] = float32(v)
	}
}

func shiftedInput(dst []float32, x, y []int8, base int32) {
	dst, y = dst[:len(x)], y[:len(x)]
	for i, v := range x {
		dst[i] = float32(int32(v) + base*int32(y[i]))
	}
}

func makeRawMethods(c layoutCase) []single.Method {
	a, b := c.inputs()
	return preparedRaw(a, b, c.n)
}

func preparedRaw(a *operand, b [benchpair.Changes]*operand, n int) []single.Method {
	var want [benchpair.Changes]answers
	for j := range b {
		want[j] = reference(a.raw, b[j].raw, n)
	}
	r := verified{y: outputs(n), want: &want}

	// All methods share one output scratch and space for two converted
	// inputs. No right operand is read from a precomputed representation.
	left, right, tmp := make([]float32, n*n), make([]float32, n*n), make([]float32, n*n)
	var fixed [count / 2][]float32
	for h := range fixed {
		i := 2 * h
		if leftSafe(a.raw[i], n) && leftSafe(a.raw[i+1], n) {
			fixed[h] = join(a.raw[i], a.raw[i+1], 256)
		}
	}
	for _, reuse := range []bool{false, true} {
		base, shift := "dense", "shift"
		if reuse {
			base, shift = "fixed", "fixedshift"
		}
		one := func(j, i int) {
			l := left
			if reuse {
				l = a.fp[i]
			} else {
				expand(l, a.raw[i])
			}
			expand(right, b[j].raw[i])
			single.SGEMM(tmp, l, right, n, n, n, n)
			vectorInts(r.y[i], tmp)
		}
		r.add(base, func(j int) {
			for i := range count {
				one(j, i)
			}
		})
		r.add(shift, func(j int) {
			for h := range count / 2 {
				i := 2 * h
				l := left
				if reuse {
					l = fixed[h]
				} else if leftSafe(a.raw[i], n) && leftSafe(a.raw[i+1], n) {
					shiftedInput(l, a.raw[i], a.raw[i+1], 256)
				} else {
					l = nil
				}
				if l == nil {
					one(j, i)
					one(j, i+1)
					continue
				}
				shiftedInput(right, b[j].raw[i], b[j].raw[i+1], 512)
				single.SGEMM(tmp, l, right, n, n, n, n)
				if vectorRead(r.y[i], r.y[i+1], tmp) {
					one(j, i+1)
				}
			}
		})
	}
	return r.out
}
