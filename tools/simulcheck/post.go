//go:build goexperiment.simd

package main

import (
	"math/bits"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { postMethods = makePostMethods }

func makePostMethods(c rectCase) []single.Method {
	a, b := c.inputs()
	return prepareRect(a, b, c.m, c.k, c.n).postStudy()
}

func (r *rectPlan) postStudy() []single.Method {
	var want [benchpair.Changes]answers
	for j := range r.b {
		want[j] = referenceRect(r.a.input, r.b[j].input, r.m, r.k, r.n)
	}
	p := postPrepare(r)
	return []single.Method{
		verifyFloat("dense", r.m*r.n, want, func(j int, dst *[count][]float32) {
			for i := range count {
				r.one(dst[i], j, i)
			}
		}),
		verifyFloat("post", r.m*r.n, want, func(j int, dst *[count][]float32) { p.run(r, j, dst) }),
	}
}

// Bound the absolute mass of a packed dot, then use its computed value
// to exclude any rounding in the summation tree. See SIMULTANEOUS.md.
// Below, "light" and "heavy" refer to the factors 1 and 2 in 2AV+UB.
const (
	postLow    = 191
	postHigh   = 190
	postWidth  = 104
	postMiddle = 511 - postWidth
	postBias1  = 64 + postWidth*256 + 64*(1<<17)
	postBias2  = 64 + (256-postWidth)*256 + 64*(1<<17)
	postMask   = (-1 << 24) | (1 << 16) | (1 << 7)
)

type weightedLine struct{ heavy, light [4]uint64 }

// A cross test can matter only if BOTH lines exceed the weighted bound.
func weighted(heavy, light []int8, lines, k int, right bool) []weightedLine {
	if k < 1 || k > 256 || len(heavy) != lines*k || len(light) != lines*k {
		panic("invalid weighted shape")
	}
	var out []weightedLine
	for i := range lines {
		var p weightedLine
		n := 0
		for j := range k {
			at := i*k + j
			if right {
				at = j*lines + i
			}
			if heavy[at] != 0 {
				p.heavy[j>>6] |= 1 << uint(j&63)
				n += 2
			}
			if light[at] != 0 {
				p.light[j>>6] |= 1 << uint(j&63)
				n++
			}
		}
		if n > postMiddle {
			out = append(out, p)
		}
	}
	return out
}

func mixCheck(a, b []weightedLine, budget int) bool {
	if budget >= 0 && len(a)*len(b) > budget {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			s := 0
			for j := range x.heavy {
				s += 2*bits.OnesCount64(x.heavy[j]&y.heavy[j]) +
					bits.OnesCount64(x.light[j]&y.light[j])
			}
			if s > postMiddle {
				return false
			}
		}
	}
	return true
}

type postPlan struct {
	left  [count / 2][]weightedLine
	right [benchpair.Changes][count / 2][]weightedLine
	pairs [benchpair.Changes][count / 2]shiftPair
}

func postPrepare(r *rectPlan) *postPlan {
	p := new(postPlan)
	for h := range p.left {
		i := 2 * h
		a, u := r.a.input[i], r.a.input[i+1]
		p.left[h] = weighted(a, u, r.m, r.k, false)
		l := join(a, u, 256)
		for j := range r.b {
			q := &r.b[j]
			if min(r.a.peak[i], q.peak[i]) > postLow || min(r.a.peak[i+1], q.peak[i+1]) > postHigh {
				continue
			}
			b, v := q.input[i], q.input[i+1]
			p.right[j][h] = weighted(v, b, r.n, r.k, true)
			p.pairs[j][h] = shiftPair{route: checked, left: l, right: join(b, v, 512)}
		}
	}
	return p
}

func (p *postPlan) run(r *rectPlan, j int, dst *[count][]float32) (packed, replaced int) {
	for h := range p.pairs[j] {
		x := &p.pairs[j][h]
		i := 2 * h
		if x.route != ordinary && mixCheck(p.left[h], p.right[j][h], comparisonLimit) {
			packed++
			z := dst[i+1]
			single.SGEMM(z, x.left, x.right, r.m, r.k, r.n, r.k)
			if !postRead(dst[i], z, z) {
				continue
			}
			replaced++
		}
		// A flag may reflect loss of the low digit, a high carry, or
		// possible inexact accumulation, so replace both outputs.
		r.one(dst[i], j, i)
		r.one(dst[i+1], j, i+1)
	}
	return
}
