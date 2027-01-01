//go:build goexperiment.simd

package main

import (
	"math/bits"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Additional guard for 128 < K <= 192. Only store masks that might
// yield an intersection with 128 or more nonzeros. Left and right
// inputs can be prepared independently. No cross test is cached.
type positions [3]uint64

func exceptional(x, y []int8, lines, k int, right bool) []positions {
	if k > 192 || k < 1 || len(x) != lines*k || len(y) != lines*k {
		panic("invalid mask shape")
	}
	var large []positions
	for _, src := range [2][]int8{x, y} {
		for i := range lines {
			var p positions
			n := 0
			for j := range k {
				at := i*k + j
				if right {
					at = j*lines + i
				}
				if src[at] != 0 {
					p[j>>6] |= 1 << uint(j&63)
					n++
				}
			}
			if n >= 128 {
				large = append(large, p)
			}
		}
	}
	return large
}

// Checking all four combinations together proves L,H<=127 and
// T<=3*127. Any discarded line already proves this for its dots.
// A negative budget allows all checks. A rejected pair runs separately.
func certify(a, b []positions, limit int) bool {
	if limit >= 0 && len(a)*len(b) > limit {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			n := bits.OnesCount64(x[0]&y[0]) + bits.OnesCount64(x[1]&y[1]) + bits.OnesCount64(x[2]&y[2])
			if n >= 128 {
				return false
			}
		}
	}
	return true
}

const comparisonLimit = 512

type extension struct {
	pairs [benchpair.Changes][count / 2]shiftPair
	a     [count / 2][]positions
	b     [benchpair.Changes][count / 2][]positions
}

func extend(r *rectPlan) *extension {
	e := &extension{pairs: r.pairs}
	for h := range count / 2 {
		i := 2 * h
		a, u := r.a.input[i], r.a.input[i+1]
		e.a[h] = exceptional(a, u, r.m, r.k, false)
		var l []float32
		for j := range r.b {
			if e.pairs[j][h].left != nil {
				l = e.pairs[j][h].left
				break
			}
		}
		if l == nil {
			l = join(a, u, 256)
		}
		for j := range r.b {
			b, v := r.b[j].input[i], r.b[j].input[i+1]
			e.b[j][h] = exceptional(b, v, r.n, r.k, true)
			p := &e.pairs[j][h]
			if p.route == ordinary {
				p.left, p.right = l, join(b, v, 512)
			}
		}
	}
	return e
}

func (e *extension) run(r *rectPlan, j int, dst *[count][]float32, limit int) (packed, repairs int) {
	for h := range e.pairs[j] {
		p := &e.pairs[j][h]
		i := 2 * h
		if p.route == ordinary && !certify(e.a[h], e.b[j][h], limit) {
			r.one(dst[i], j, i)
			r.one(dst[i+1], j, i+1)
			continue
		}
		packed++
		z := dst[i+1]
		single.SGEMM(z, p.left, p.right, r.m, r.k, r.n, r.k)
		if vectorReadFloat(dst[i], z, z) && p.route != direct {
			r.one(z, j, i+1)
			repairs++
		}
	}
	return
}

func extraMethods(r *rectPlan, want [benchpair.Changes]answers) []single.Method {
	e := extend(r)
	size := r.m * r.n
	return []single.Method{
		verifyFloat("overlap", size, want, func(j int, dst *[count][]float32) { e.run(r, j, dst, -1) }),
		verifyFloat("limited", size, want, func(j int, dst *[count][]float32) { e.run(r, j, dst, comparisonLimit) }),
	}
}
