//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { rectMethods = makeRectMethods }

type rectOperand struct {
	input six
	fp    [count][]float32
	peak  [count]int
}

func rectPrepare(data six, m, n int, columns bool) (r rectOperand) {
	r.input = data
	for j, src := range data {
		if len(src) != m*n {
			panic("rect shape")
		}
		r.fp[j] = make([]float32, len(src))
		for i, v := range src {
			if v < -1 || v > 1 {
				panic("non-ternary")
			}
			r.fp[j][i] = float32(v)
		}
		step, outer := 1, n
		rows, k := m, n
		if columns {
			step, outer = n, 1
			rows, k = n, m
		}
		for i := range rows {
			s := 0
			for t := range k {
				if src[i*outer+t*step] != 0 {
					s++
				}
			}
			r.peak[j] = max(r.peak[j], s)
		}
	}
	return
}

type rectPlan struct {
	a       rectOperand
	b       [benchpair.Changes]rectOperand
	pairs   [benchpair.Changes][count / 2]shiftPair
	m, k, n int
}

func prepareRect(left six, right [benchpair.Changes]six, m, k, n int) *rectPlan {
	r := &rectPlan{a: rectPrepare(left, m, k, false), m: m, k: k, n: n}
	for j := range right {
		r.b[j] = rectPrepare(right[j], k, n, true)
	}
	for h := range r.pairs[0] {
		i := 2 * h
		var l []float32
		for j := range right {
			a, b := &r.a, &r.b[j]
			mode := shiftRoute(a.peak[i], a.peak[i+1], b.peak[i], b.peak[i+1])
			if mode == ordinary {
				continue
			}
			if l == nil {
				l = join(a.input[i], a.input[i+1], 256)
			}
			r.pairs[j][h] = shiftPair{route: mode, left: l, right: join(b.input[i], b.input[i+1], 512)}
		}
	}
	return r
}

func (r *rectPlan) one(dst []float32, j, h int) {
	single.SGEMM(dst, r.a.fp[h], r.b[j].fp[h], r.m, r.k, r.n, r.k)
}

// If tmp is nil, the product uses its own high output. The reader
// loads each source value before overwriting it and never looks back.
// This also works if the aggregate flag requires replacing the high output.
func (r *rectPlan) run(j int, dst *[count][]float32, tmp []float32) (repairs int) {
	for h := range r.pairs[j] {
		i, p := 2*h, &r.pairs[j][h]
		if p.route == ordinary {
			r.one(dst[i], j, i)
			r.one(dst[i+1], j, i+1)
			continue
		}
		z := tmp
		if z == nil {
			z = dst[i+1]
		}
		single.SGEMM(z, p.left, p.right, r.m, r.k, r.n, r.k)
		if vectorReadFloat(dst[i], dst[i+1], z) && p.route == checked {
			r.one(dst[i+1], j, i+1)
			repairs++
		}
	}
	return
}

func makeRectMethods(c rectCase, overlap bool) []single.Method {
	left, right := c.inputs()
	r := prepareRect(left, right, c.m, c.k, c.n)
	return r.methods(overlap)
}

func (r *rectPlan) methods(overlap bool) []single.Method {
	var want [benchpair.Changes]answers
	size := r.m * r.n
	tmp := make([]float32, size)
	for j := range r.b {
		want[j] = referenceRect(r.a.input, r.b[j].input, r.m, r.k, r.n)
	}
	dense := verifyFloat("dense", size, want, func(j int, dst *[count][]float32) {
		for h := range dst {
			r.one(dst[h], j, h)
		}
	})
	inplace := verifyFloat("inplace", size, want, func(j int, dst *[count][]float32) { r.run(j, dst, nil) })
	if overlap {
		return append([]single.Method{dense, inplace}, extraMethods(r, want)...)
	}
	return []single.Method{
		dense,
		verifyFloat("separate", size, want, func(j int, dst *[count][]float32) { r.run(j, dst, tmp) }),
		inplace,
	}
}
