//go:build exhaustive

package hierarchy

import (
	"slices"
	"testing"
)

// Small independent search. Work backward from goal coefficients in
// the additive monoid. Collapse a string of multipliers to its product;
// charge only distinct noninput values that aren't addition results.
// An operand may be an addition result, a multiple of one or a
// multiple of a raw input. Using the same operand twice is allowed.
type tiny [4]uint8

func (x tiny) norm() int {
	return int(x[0]) + int(x[1]) + int(x[2]) + int(x[3])
}

type route struct{ gate, value tiny }
type pairRoute struct{ left, right route }

type enumerator struct {
	splits map[tiny][]pairRoute
}

func predecessors(w tiny) []route {
	var opts []route
	g := int64(0)
	for _, x := range w {
		g = gcd(g, int64(x))
	}
	for d := int64(1); d <= g; d++ {
		if g%d != 0 {
			continue
		}
		var pred tiny
		for j, v := range w {
			pred[j] = v / uint8(d)
		}
		opts = append(opts, route{pred, w})
	}
	return opts
}

func (e enumerator) choices(x tiny) []pairRoute {
	if items, ok := e.splits[x]; ok {
		return items
	}
	var out []pairRoute
	var visit func(int, tiny, tiny)
	visit = func(i int, a, b tiny) {
		if i < 4 {
			for v := uint8(0); v <= x[i]; v++ {
				a[i], b[i] = v, x[i]-v
				visit(i+1, a, b)
			}
			return
		}
		if a.norm() == 0 || b.norm() == 0 || slices.Compare(a[:], b[:]) > 0 {
			return
		}
		for _, p := range predecessors(a) {
			for _, q := range predecessors(b) {
				out = append(out, pairRoute{p, q})
			}
		}
	}
	visit(0, tiny{}, tiny{})
	e.splits[x] = out
	return out
}

// No more than seven additions for m<=4. Select the largest pending
// demand first; all its predecessors have strictly smaller norm.
type requests struct {
	gates      [7]tiny
	used, done int
	mult       [18]tiny
	products   int
}

func (r *requests) require(x route, limit int) bool {
	if x.gate.norm() > 1 && !slices.Contains(r.gates[:r.used], x.gate) {
		if r.used == limit {
			return false
		}
		r.gates[r.used] = x.gate
		r.used++
	}
	if x.value != x.gate && !slices.Contains(r.mult[:r.products], x.value) {
		r.mult[r.products] = x.value
		r.products++
	}
	return true
}

func (e enumerator) cheaper(r requests, limit, bound int) bool {
	extra := 0
	for _, v := range r.mult[:r.products] {
		if !slices.Contains(r.gates[:r.used], v) {
			extra++
		}
	}
	if extra-(limit-r.used) >= bound {
		return false
	}
	if r.done == r.used {
		return true
	}
	k := r.done
	for j := r.done + 1; j < r.used; j++ {
		if r.gates[j].norm() > r.gates[k].norm() {
			k = j
		}
	}
	r.gates[r.done], r.gates[k] = r.gates[k], r.gates[r.done]
	r.done++
	for _, p := range e.choices(r.gates[r.done-1]) {
		s := r
		if s.require(p.left, limit) && s.require(p.right, limit) && e.cheaper(s, limit, bound) {
			return true
		}
	}
	return false
}

func (e enumerator) below(v, d []int64) (bool, bool) {
	m := len(v)
	limit := 2*m - 1
	bound := directFactors(v, d)
	var y [4]tiny
	primitive := true
	for i := range m {
		if d[i] > 1 {
			bound++
		}
		g := int64(0)
		for j, z := range v {
			if i == j {
				z += d[i]
			}
			g = gcd(g, z)
			y[i][j] = uint8(z)
		}
		primitive = primitive && g == 1
	}
	var pick func(int, requests) bool
	pick = func(i int, r requests) bool {
		if i == m {
			return e.cheaper(r, limit, bound)
		}
		for _, p := range predecessors(y[i]) {
			s := r
			if s.require(p, limit) && pick(i+1, s) {
				return true
			}
		}
		return false
	}
	return primitive, pick(0, requests{})
}

func TestUnrestrictedPositive(t *testing.T) {
	e := enumerator{splits: make(map[tiny][]pairRoute)}
	for _, tc := range []struct{ m, max, total, primitive, below int }{
		{3, 5, 4375, 2886, 1}, {4, 2, 80, 57, 0},
	} {
		m := tc.m
		v, d := make([]int64, m), make([]int64, m)
		total, primitive, below := 0, 0, 0
		var walk func(int)
		walk = func(i int) {
			if i == 2*m {
				total++
				prim, less := e.below(v, d)
				if prim {
					primitive++
				}
				if less {
					below++
					if prim || !slices.Equal(v, []int64{2, 4, 4}) || !slices.Equal(d, []int64{2, 2, 2}) {
						t.Fatal("cheaper", v, d)
					}
				}
				return
			}
			a, j, lo := d, i-m, int64(1)
			if i < m {
				a, j = v, i
				if j > 0 {
					lo = v[j-1]
				}
			}
			for x := lo; x <= int64(tc.max); x++ {
				a[j] = x
				walk(i + 1)
			}
		}
		walk(0)
		t.Log(m, total, primitive, below)
		if total != tc.total || primitive != tc.primitive || below != tc.below {
			t.Fatal(tc, total, primitive, below)
		}
	}
}
