//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"math"
	"testing"
)

func TestSixProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	count := sixStats{}
	for id, k := range []int{1, 384, 408, 438, 460, 765, 896, 1024, 1088, 1152, 394, 434, 480} {
		lanes := []int{1, 16, 16, 17, 32, 1, 17, 16, 19, 16, 16, 16, 16}[id]
		r := drawRows(rectCase{"six-products", 4, k, 132 * lanes, uint64(617 + id)})
		clear(r.b[2])
		for l := range k {
			r.a[l] = 1
			for j := range r.n {
				pos := l*r.n + j
				r.b[0][pos] = 1
				r.b[1][pos] = int8(1 - 2*(2*l/k))
			}
			h := r.n / 3
			// All main and check outputs vanish at the selected base.
			if k == 408 || k == 438 || k == 460 || k == 394 || k == 434 || k == 480 {
				for lane := range lanes {
					for _, j := range []int{1, 2, 3} {
						r.b[2][l*r.n+j*lanes+lane] = 1
						r.b[2][h+j*lanes+lane] = -1
					}
					for _, j := range []int{0, 18, 19} {
						r.b[2][l*r.n+j*lanes+lane] = -1
						r.b[2][h+j*lanes+lane] = 1
					}
				}
			} else if k == 384 {
				for lane := range lanes {
					for j := range 6 {
						r.b[2][l*r.n+j*lanes+lane] = int8(1 - 2*(2*l/k))
					}
					if l < 100 {
						r.b[2][l*r.n+6*lanes+lane] = 1
					}
				}
			} else {
				r.b[2][l*r.n] = 1
				r.b[2][l*r.n+h+1] = -1
			}
		}
		r.reference()
		m, w := r.supports(), r.partWork()
		for j := range r.b {
			for _, base := range []int{408, 438, 460, 394, 434, 480, 2} {
				p := r.sixPlan(j, m, base)
				for _, energy := range []bool{false, true} {
					for _, top := range []bool{false, true} {
						for i := range w.dst {
							w.dst[i] = float32(math.NaN())
						}
						s := p.run(w, j, energy, top)
						checkPartOutput(t, r, w, j, "sixsum")
						if s.alerts != s.passedTop+s.selective+s.full || s.dots%3 != 0 || s.dots > r.m*r.n {
							t.Fatal(k, j, base, energy, top, s)
						}
						count.passedTop += s.passedTop
						count.badMain += s.badMain
						count.full += s.full
					}
				}
			}
		}
	}
	if min(count.passedTop, count.badMain, count.full) == 0 {
		t.Fatal(count)
	}
}

// Exercise the slow path with an independently invalidated check. A
// nonfinite check cannot be rescued even with small, finite candidates.
func TestSixBadCheck(t *testing.T) {
	r := drawRows(rectCase{"bad-check", 1, 64, 132 * 17, 607})
	m := r.supports()
	p := r.sixPlan(0, m, 408)
	raw, out := p.scratch, make([]float32, r.n)
	for i, x := range p.packed {
		raw[i%p.width] += float32(r.a[i/p.width]) * x
	}
	for lane := range p.q {
		raw[p.h+lane] = float32(math.Inf(1))
		if lane%2 == 0 {
			raw[p.h+lane] = float32(math.NaN())
		}
	}
	for _, energy := range []bool{true, false} {
		start := m.weight[0] * p.q
		limit := p.limit[start:][:p.q]
		var bad bool
		if energy {
			limit = p.energy[start:][:p.q]
			bad = splitSixEnergy(p, out, raw, limit)
		} else {
			bad = splitSixMax(p, out, raw, limit)
		}
		if !bad {
			t.Fatal("accepted invalid checks")
		}
		var st sixStats
		p.repair(0, 0, out, raw, limit, p.bounds[start:], true, &st)
		if st.full != p.q || st.badCheck != p.q || st.dots != r.n {
			t.Fatal(st)
		}
		for i, x := range out {
			if x != float32(r.want[0][i]) {
				t.Fatal(i, x, r.want[0][i])
			}
		}
	}
}
