package main

import "testing"

// Each selected low output is ±408 and its middle output is ∓1.
// The main columns and the shared check all vanish, without overflow.
// The extra bound must reject even a zero digit and zero residual.
func TestSidonExactCollision(t *testing.T) {
	const k, h = 408, 44
	cases := []struct {
		c           sidonCode
		plus, minus []int
	}{
		{sidonWeights(), []int{1, 2, 3}, []int{0, 18, 19}},
		{cubicWeights(), []int{1, 4, 5, 43}, []int{0, 2, 11, 42}},
	}
	for _, tc := range cases {
		d := tc.c.distance
		r := drawRows(rectCase{"collision", 1, k, 3 * h, 606})
		clear(r.b[0])
		for i := range k {
			r.a[i] = 1
			for _, j := range tc.plus {
				r.b[0][i*3*h+j] = 1
				r.b[0][h+j] = -1
			}
			for _, j := range tc.minus {
				r.b[0][i*3*h+j] = -1
				r.b[0][h+j] = 1
			}
		}
		r.reference()
		m := r.supports()
		p := r.sidonPlan(0, m, tc.c, h)
		raw, dst := make([]float32, p.width), make([]float32, 3*h)
		for i, x := range p.packed {
			raw[i%p.width] += x
		}
		for i, x := range raw {
			if x != 0 {
				t.Fatal(d, "observation", i, x)
			}
		}
		if len(tc.plus)+len(tc.minus) != d || r.want[0][0] != -408 || p.scalar(dst, raw, 0, 0) {
			t.Fatal(d, "expected a zero candidate with a matching check")
		}
		if p.gram[0] != d*k || p.radii[k] != -1 || !p.scalar(dst, raw, 0, p.radii[k]) {
			t.Fatal(d, p.gram[0], p.radii[k])
		}
		var st sidonStats
		p.repair(0, 0, dst, raw, p.radii[k:], false, &st)
		for i, v := range r.want[0] {
			if dst[i] != float32(v) {
				t.Fatal(d, i, dst[i], v)
			}
		}
		if st.alerts != 1 || st.dots != 3*h || st.badMain != 0 || st.badCheck != 0 {
			t.Fatal(d, st)
		}
	}
}
