package main

import (
	"math/bits"
	"testing"
)

func TestJointExhaustive(t *testing.T) {
	const n = 9
	all := allShapes(n)
	checks := 0
	for degree := 2; degree <= 9; degree++ {
		for p := 1; p <= 8; p++ {
			for w := 1; w <= 8; w++ {
				got := jointCost(n, degree, p, w)
				for d := 2; d <= n; d++ {
					want := impossible
					for _, s := range all[d] {
						if s.degree <= degree && s.p <= p && s.w <= w && s.cost < want {
							want = s.cost
						}
					}
					if got[d] != want {
						t.Fatalf("B=%d p=%d w=%d d=%d got %d want %d", degree, p, w, d, got[d], want)
					}
					if degree == 2 && (binaryCapacity(n, p, w) >= d) != (want == 0) {
						t.Fatalf("binary capacity p=%d w=%d d=%d", p, w, d)
					}
					checks++
				}
			}
		}
	}
	if checks != 4096 {
		t.Fatalf("joint checks: %d", checks)
	}
	t.Logf("joint checks=%d", checks)
}

func TestParetoExamples(t *testing.T) {
	for _, tc := range []struct {
		d, b, h, w int
		want       int64
	}{
		{7, 3, 2, 2, impossible},
		{7, 3, 2, 3, 6},
		{7, 3, 3, 2, 2},
		{8, 2, 3, 3, impossible},
		{8, 2, 4, 3, 0},
		{8, 2, 3, 4, 0},
		{10, 4, 2, 3, 21},
	} {
		got := jointCost(tc.d, tc.b, tc.h, tc.w)[tc.d]
		if got != tc.want {
			t.Fatalf("%+v: got %d", tc, got)
		}
	}
	for _, tc := range []struct {
		d, degree int
		budget    int64
		f         frac
		w         int
		fWhenW    frac
		wWhenF    int
	}{
		{7, 3, 6, fraction(5, 2), 2, integer(3), 3},
		{8, 2, 0, integer(3), 3, integer(4), 4},
	} {
		all := allShapes(tc.d)[tc.d]
		optF, optW := integer(100), 100
		revF, revW := integer(100), 100
		for _, s := range all {
			if s.degree > tc.degree || s.cost > tc.budget {
				continue
			}
			f := s.ratio()
			if f.less(optF) || (f == optF && s.w < revW) {
				optF, revW = f, s.w
			}
			if s.w < optW || (s.w == optW && f.less(revF)) {
				optW, revF = s.w, f
			}
		}
		if optF != tc.f || optW != tc.w || revF != tc.fWhenW || revW != tc.wWhenF {
			t.Fatalf("%+v: forward first (%v,%d), reverse first (%v,%d)", tc, optF, revW, revF, optW)
		}
	}
}

// Use shared summaries for the full diagonal blocks; only the top shapes
// are enumerated. None of the large physical coefficient matrices is built.
func diagonal(degree, w int) []*shape {
	cache := make(map[[2]int]*shape)
	var visit func(int, int) *shape
	visit = func(a, b int) *shape {
		if a == 0 || b == 0 {
			return raw()
		}
		key := [2]int{a, b}
		if z := cache[key]; z != nil {
			return z
		}
		z := make([]*shape, degree)
		for i := range z {
			z[i] = visit(a-indicator(i+1 < degree), b-indicator(i > 0))
		}
		cache[key] = compose(z)
		return cache[key]
	}
	v := make([]*shape, w)
	for i := range v {
		v[i] = visit(i+1, w-i)
	}
	return v
}

func graft(u *shape, blocks []*shape) *shape {
	if u.n == 1 {
		return blocks[0]
	}
	s := make([]*shape, len(u.kids))
	for i, kid := range u.kids {
		s[i] = graft(kid, blocks[:kid.n])
		blocks = blocks[kid.n:]
	}
	return compose(s)
}

func TestSaturation(t *testing.T) {
	all := allShapes(8)
	top, binary := 0, 0
	for b := 2; b <= 8; b++ {
		for w := 2; w <= 8; w++ {
			blocks := diagonal(b, w)
			n := 0
			for _, s := range blocks {
				n += s.n
			}
			want := int64(n-w) * extra(b) / int64(b-1)
			best, worst := 100, 0
			for _, q := range all[w] {
				if q.degree > b {
					continue
				}
				s := graft(q, blocks)
				top++
				if s.n != n || s.w != w || s.p != w+q.g || s.cost != want+q.cost {
					t.Fatalf("B=%d w=%d top=%+v got %+v", b, w, q.measure, s.measure)
				}
				if q.degree == 2 {
					binary++
					if s.cost != want || s.ratio() != integer(s.p) {
						t.Fatalf("binary B=%d w=%d rho=%v P=%d cost=%d want=%d", b, w, s.ratio(), s.p, s.cost, want)
					}
					best = minInt(best, s.p)
					worst = maxInt(worst, s.p)
				}
			}
			if best != w+bits.Len(uint(w-1)) || worst != 2*w-1 {
				t.Fatalf("top extremes B=%d w=%d min=%d max=%d", b, w, best, worst)
			}
			u, d, e, err := saturated(b, w)
			if n > maxLeaves {
				if err == nil {
					t.Fatalf("accepted d=%d", n)
				}
				continue
			}
			if err != nil || d != n || e != want {
				t.Fatalf("B=%d w=%d got d=%d E=%d %v, want d=%d E=%d", b, w, d, e, err, n, want)
			}
			if v := inspect(u); v.n != n || v.degree != b || v.cost != want || v.p != best || v.w != w {
				t.Fatalf("B=%d w=%d diagonal witness %+v", b, w, v)
			}
		}
	}
	if top != 31075 || binary != 4375 {
		t.Fatalf("tops=%d binary=%d", top, binary)
	}
	t.Logf("tops=%d binary=%d", top, binary)
}
