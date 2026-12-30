package main

import (
	"sort"
	"testing"
)

// Exact arithmetic for these small fixtures only. Even the larger
// diagonal-block checks have unreduced products below 2^30.
type frac struct{ n, d int64 }

func fraction(n, d int64) frac {
	a, b := n, d
	if a < 0 {
		a = -a
	}
	for b != 0 {
		a, b = b, a%b
	}
	return frac{n / a, d / a}
}

func integer(n int) frac { return frac{int64(n), 1} }
func (v frac) plus(z frac) frac {
	return fraction(v.n*z.d+z.n*v.d, v.d*z.d)
}
func (v frac) less(z frac) bool { return v.n*z.d < z.n*v.d }
func (v frac) max(z frac) frac {
	if v.less(z) {
		return z
	}
	return v
}

// Oracle separate from the price and joint DPs. p and g use internal
// and physical endpoints respectively. v is the subset recurrence for
// the four directional scores; its role is a cross-check, not a premise
// of the structural bounds. See the note for the handling of raw leaves.
type shape struct {
	measure
	g    int
	v    [4]frac
	kids []*shape
}

func raw() *shape { return &shape{measure: measure{n: 1, w: 1}} }

func indicator(ok bool) int {
	if ok {
		return 1
	}
	return 0
}

func compose(kids []*shape) *shape {
	m := len(kids)
	u := &shape{
		measure: measure{p: 1, degree: m, w: 1},
		kids:    append([]*shape(nil), kids...),
		v:       [4]frac{integer(0), integer(1), integer(1), integer(2)},
	}
	// Count all possible interval splits directly, less the mandatory m-1.
	for width := 2; width <= m; width++ {
		u.cost += int64((m - width + 1) * (width - 1))
	}
	u.cost -= int64(m - 1)
	active := 0
	for i, kid := range kids {
		l, r := indicator(i > 0), indicator(i+1 < m)
		u.n += kid.n
		u.degree = maxInt(u.degree, kid.degree)
		u.cost += kid.cost
		u.a = maxInt(u.a, kid.a+r)
		u.b = maxInt(u.b, kid.b+l)
		u.w = maxInt(u.w, kid.w)
		u.g = maxInt(u.g, kid.g+l+r)
		if kid.p > 0 {
			active |= 1 << i
			u.p = maxInt(u.p, kid.p+l+r)
		}
		for j := i + 1; j < m; j++ {
			u.w = maxInt(u.w, kid.a+kids[j].b+indicator(j > i+1))
		}
	}
	u.w = maxInt(u.w, maxInt(u.a, u.b))
	for mask := active; mask > 0; mask = (mask - 1) & active {
		k, adj := 0, 0
		var total [4]frac
		for f := range total {
			total[f] = integer(0)
		}
		for i, kid := range kids {
			if (mask>>i)&1 == 0 {
				continue
			}
			k++
			adj += (mask >> (i + 1)) & 1
			dir := 2*indicator(i > 0) + indicator(i+1 < m)
			for f := range total {
				total[f] = total[f].plus(kid.v[f|dir])
			}
		}
		l, r := mask&1, mask>>(m-1)
		gain := [4]int{maxInt(0, 2*k-3), 2*k - 1 - r, 2*k - 1 - l, 2*k - l - r}
		for f, z := range total {
			z = z.plus(integer(gain[f] - adj))
			u.v[f] = u.v[f].max(fraction(z.n, z.d*int64(k)))
		}
	}
	if m >= 4 && active == 1|(1<<(m-1)) {
		u.v[0] = u.v[0].max(fraction(8, 5))
	}
	return u
}

func (u *shape) ratio() frac { return u.v[0].plus(integer(1)) }

func allShapes(n int) [][]*shape {
	sets := make([][]*shape, n+1)
	sets[1] = []*shape{raw()}
	for d := 2; d <= n; d++ {
		var rec func([]*shape, int)
		rec = func(seq []*shape, left int) {
			if left == 0 {
				sets[d] = append(sets[d], compose(seq))
				return
			}
			for k := 1; k <= left && k < d; k++ {
				for _, kid := range sets[k] {
					rec(append(seq, kid), left-k)
				}
			}
		}
		rec(nil, d)
	}
	return sets
}

// Count one group for all fully contained siblings and recurse into
// partial siblings. This oracle never evaluates the a,b,w recurrence.
func intervalCover(t *shape, l, r int) int {
	if l == 0 && r == t.n {
		return 1
	}
	start, total := 0, 0
	full := false
	for _, kid := range t.kids {
		end := start + kid.n
		if l <= start && end <= r {
			full = true
		} else if l < end && start < r {
			total += intervalCover(kid, maxInt(0, l-start), minInt(kid.n, r-start))
		}
		start = end
	}
	return total + indicator(full)
}

func checkShape(t *testing.T, s *shape) {
	n := s.n
	a, b, w := 0, 0, 0
	for i := 0; i < n; i++ {
		for j := i + 1; j <= n; j++ {
			c := intervalCover(s, i, j)
			w = maxInt(w, c)
			if i > 0 && j == n {
				a = maxInt(a, c)
			}
			if i == 0 && j < n {
				b = maxInt(b, c)
			}
		}
	}
	if a != s.a || b != s.b || w != s.w {
		t.Fatalf("cover enumerated %d %d %d, recurrence %+v", a, b, w, s.measure)
	}
	f := s.ratio()
	if s.v[3] != integer(s.p+1) || !s.v[1].less(s.v[3]) || !s.v[2].less(s.v[3]) ||
		integer(a+w-1).less(s.v[1]) || integer(b+w-1).less(s.v[2]) ||
		f.less(integer(s.p)) || !f.less(integer(s.p+2)) ||
		(len(s.kids) == 2 && !f.less(integer(s.p+1))) ||
		integer(2*w-1).less(f) || (w > 1 && f.less(fraction(int64(w+2), 2))) {
		t.Fatalf("directional score check failed: %+v v=%v", s.measure, s.v)
	}
}

func classify(f frac) string {
	switch f {
	case integer(1):
		return "1"
	case integer(2):
		return "2"
	case fraction(5, 2):
		return "5/2"
	case fraction(13, 5):
		return "13/5"
	}
	if f.less(integer(3)) {
		return "unexpected below three"
	}
	return ">=3"
}

func summarizeTree(u *tree) *shape {
	if len(u.kids) == 0 {
		return raw()
	}
	kids := make([]*shape, len(u.kids))
	for i, v := range u.kids {
		kids[i] = summarizeTree(v)
	}
	return compose(kids)
}

func checkBudget(t *testing.T, all []*shape, d, b int, e int64) {
	best, bestP := integer(100), 100
	for _, s := range all {
		if s.degree <= b && s.cost <= e {
			bestP = minInt(bestP, s.p)
			if f := s.ratio(); f.less(best) {
				best = f
			}
		}
	}
	c := certify(d, b, e)
	u := c.witness(d)
	z := summarizeTree(u)
	if bestP < c.h || bestP > c.h+1 || best.less(integer(c.h)) || !best.less(integer(c.h+2)) ||
		z.n != d || z.degree > b || z.cost > e || z.p > c.h+1 || !z.ratio().less(integer(c.h+2)) ||
		inspect(u) != z.measure {
		t.Fatalf("d=%d B=%d E=%d h=%d bestP=%d bestF=%v witness=%+v", d, b, e, c.h, bestP, best, z.measure)
	}
	got, q := belowThree(d, b, e)
	if got != classify(best) || (q == nil) != (got == ">=3") {
		t.Fatalf("small d=%d B=%d E=%d got %s, want %v", d, b, e, got, best)
	}
	if q != nil {
		s := summarizeTree(q)
		if s.n != d || s.cost > e || s.degree > b || s.ratio() != best || inspect(q) != s.measure {
			t.Fatalf("small witness d=%d B=%d E=%d got %+v", d, b, e, s.measure)
		}
	}
}

func TestSmallExhaustive(t *testing.T) {
	sets := allShapes(9)
	shapes, checks, levels := 0, 0, 0
	for d := 2; d <= 9; d++ {
		for _, s := range sets[d] {
			checkShape(t, s)
			shapes++
		}
		for b := 2; b <= d; b++ {
			seen := make(map[int64]bool)
			var costs []int64
			for _, s := range sets[d] {
				if s.degree <= b && !seen[s.cost] {
					seen[s.cost] = true
					costs = append(costs, s.cost)
				}
			}
			sort.Slice(costs, func(i, j int) bool { return costs[i] < costs[j] })
			for _, fee := range costs {
				checkBudget(t, sets[d], d, b, fee)
				levels++
				checks++
				if fee > 0 {
					checkBudget(t, sets[d], d, b, fee-1)
					checks++
				}
			}
		}
	}
	if shapes != 26232 || levels != 256 || checks != 476 {
		t.Fatalf("shapes=%d levels=%d checks=%d", shapes, levels, checks)
	}
	t.Logf("shapes=%d levels=%d price_checks=%d", shapes, levels, checks)
}
