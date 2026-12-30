package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Evaluate the definition independently at each k. Pair profiles
// in this test may be arbitrary and need not come from a matrix.
func linkMarkDirect(rows []linkMarkType, dist [][]linkMarkType, k int) (base, vertices, edges int) {
	at := func(x linkMarkType) int { return max(x.low, x.start-k) }
	var marked []int
	for i, x := range rows {
		f := at(x)
		base += min(x.copies, f)
		if f <= x.copies {
			continue
		}
		ok := true
		for j, y := range rows {
			if i != j && at(dist[i][j]) <= 1 && max(f-1, at(y)) <= y.copies {
				ok = false
				break
			}
		}
		if ok {
			for _, j := range marked {
				if at(dist[i][j]) <= 2 {
					edges++
				}
			}
			marked = append(marked, i)
		}
	}
	return base, len(marked), edges
}

func TestLinkMarkSweep(t *testing.T) {
	r := rand.New(rand.NewPCG(384173, 5620))
	for trial := range 600 {
		n, u := 1+r.IntN(35), 1+r.IntN(24)
		draw := func() linkMarkType {
			start := r.IntN(n + 1)
			return linkMarkType{low: r.IntN(start + 1), start: start, copies: 1 + r.IntN(6)}
		}
		rows := make([]linkMarkType, u)
		d := make([][]linkMarkType, u)
		for i := range rows {
			rows[i] = draw()
			d[i] = make([]linkMarkType, u)
			for j := 0; j < i; j++ {
				z := draw()
				d[i][j], d[j][i] = z, z
			}
		}
		s := newLinkMarks(rows, n)
		for i := range rows {
			for _, j := range r.Perm(u) {
				s.pair(i, j, d[i][j].low, d[i][j].start)
			}
			s.finish(i)
		}
		want := make([]int, n)
		v := 0
		var e int64
		for k := range n {
			v += s.nodes[k]
			e += s.edges[k]
			b, a, pairs := linkMarkDirect(rows, d, k)
			if s.base[k] != b || v != a || e != int64(pairs) {
				t.Fatal(trial, k, s.base[k], b, v, a, e, pairs)
			}
			want[k] = b
			if a != 0 {
				want[k] += (a*a + a + 2*pairs - 1) / (a + 2*pairs)
			}
		}
		if got := s.terms(); !slices.Equal(got, want) {
			t.Fatal(trial, got, want)
		}
	}
}

func TestLinkMarkWideCounts(t *testing.T) {
	// Simulate many vertices without allocating the full input.
	const a = 1 << 23
	const complete = int64(a) * (a - 1) / 2
	s := linkMarks{
		base:  []int{a, a, a},
		nodes: []int{a, 0, -a, 0},
		edges: []int64{0, complete, -complete, 0},
	}
	want := []int{2 * a, a + 1, a}
	if got := s.terms(); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestLinkMarkExamples(t *testing.T) {
	// A minimum over row partitions need not have convex prices.
	a := []int64{1, 0, 0, 0, 1, 0, 2, 1, 1}
	out, err := LinkBounds(a, 3, 3, false)
	if err != nil || len(out) != 3 {
		t.Fatal(out, err)
	}
	old, want := []int{8, 7, 8}, []int{8, 9, 8}
	for k, v := range out {
		if v.UnmarkedLower != old[k] || v.MarkLower != want[k] || v.Lower != want[k] {
			t.Fatal(k, v)
		}
	}
	// A clean anchor can absorb one type at unit distance. Two
	// marked types at distance two can share their extra payment.
	for _, tc := range []struct {
		x       []int64
		n, want int
	}{
		{[]int64{1, 0, 1, 1}, 2, 4},
		{[]int64{1, 1, 0, 1, 0, 1}, 3, 6},
	} {
		p, e := LinkBounds(tc.x, 2, tc.n, false)
		if e != nil || p[0].MarkLower != tc.want {
			t.Fatal(tc, p, e)
		}
	}
	// The chord bound uses a shared column tree, even when the
	// individual support minima are all attainable separately.
	b := []int64{1, 0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 1, 0, 1, 1}
	p, err := LinkBounds(b, 5, 3, false)
	if err != nil || p[2].Lower != 8 {
		t.Fatal(p, err)
	}
	q, err := LinkBoundsWeighted(b, 5, 3, false)
	if err != nil || q[2].Lower != 10 || q[2].MarkLower != 10 {
		t.Fatal(q, err)
	}
	if _, err := LinkBoundsWeighted(nil, 1, 1, true); err != ErrShape {
		t.Fatal(err)
	}
}

// One group per nonzero type is optimal with enough copies. Check
// that the signed edge oracle on a single representative of each
// type reproduces the strengthened lower bound for every k.
func TestLinkMarkManyCopies(t *testing.T) {
	const n = 4
	types := []int64{
		-1 << 63, 7, -7, 0,
		-1 << 63, 5, 5, 3,
		1<<63 - 1, 1, -2, -(1 << 62),
		1, 1, -1, -1,
	}
	a := make([]int64, n) // A single zero row is harmless.
	for i := 0; i < len(types); i += n {
		for j := 0; j < n+i/n; j++ {
			a = append(a, types[i:i+n]...)
		}
	}
	for _, no := range []bool{false, true} {
		want := linkOracle(n, func(u, v int) int {
			price := 2 * oracleCost(types, n, nil, 0, u, v, no)
			if u != 0 && v != 0 {
				price++
			}
			return price
		})
		got, err := LinkBoundsWeighted(a, len(a)/n, n, no)
		if err != nil || len(got) != n {
			t.Fatal(no, got, err)
		}
		for k, p := range got {
			if p.Lower != want[k] || p.MarkLower != want[k] {
				t.Fatal(no, k, p, want[k])
			}
		}
	}
}

// The reference enumerates all row partitions and all labelled
// spanning trees via Prüfer sequences (see linkbound_test.go).
func TestLinkMarkTiny(t *testing.T) {
	type counts struct {
		all, oldExact, exact, weightedExact, improved, improvedMin int
	}
	for _, tc := range []struct {
		m, n, alphabet int
		noSigns        bool
		want           counts
	}{
		{4, 3, 2, false, counts{990, 849, 930, 930, 81, 39}},
		{4, 3, 2, true, counts{990, 898, 949, 949, 51, 33}},
		{4, 2, 3, true, counts{990, 868, 964, 964, 97, 83}},
		{3, 3, 3, false, counts{10962, 9327, 9579, 9579, 264, 240}},
		{3, 3, 3, true, counts{10962, 9626, 9848, 9848, 228, 204}},
		{5, 3, 2, false, counts{2376, 1856, 2158, 2185, 313, 150}},
	} {
		if testing.Short() && tc.want.all > 1000 {
			continue
		}
		m, n := tc.m, tc.n
		a := make([]int64, m*n)
		num := 1
		for range n {
			num *= tc.alphabet
		}
		var c counts
		var gen func(int, int)
		gen = func(i, first int) {
			if i < m {
				for row := first; row < num; row++ {
					z := row
					for j := range n {
						a[i*n+j] = int64(z % tc.alphabet)
						z /= tc.alphabet
					}
					gen(i+1, row)
				}
				return
			}
			opt := boundOracle(a, m, n, tc.noSigns)
			p, err := LinkBounds(a, m, n, tc.noSigns)
			if err != nil || len(p) != n {
				t.Fatal(tc, a, p, err)
			}
			q, err := LinkBoundsWeighted(a, m, n, tc.noSigns)
			if err != nil || len(q) != n {
				t.Fatal(tc, a, q, err)
			}
			oldMin, newMin := 2*m*n+n, 2*m*n+n
			for k, v := range p {
				w := q[k]
				if v.Lower != max(v.UnmarkedLower, v.MarkLower) ||
					w.Lower != max(w.UnmarkedLower, w.MarkLower) ||
					v.UnmarkedLower != w.UnmarkedLower || v.RowLower != w.RowLower ||
					v.PlainTerms != w.PlainTerms || v.EdgeTerms != w.EdgeTerms ||
					v.UnmarkedLower < max(v.RowLower, k+2*v.EdgeTerms) ||
					w.MarkLower < v.MarkLower || w.Lower > opt[k] ||
					v.MarkLower < k || (v.MarkLower-k)%2 != 0 || (w.MarkLower-k)%2 != 0 {
					t.Fatal(tc, a, k, v, w, opt[k])
				}
				c.all++
				if v.UnmarkedLower == opt[k] {
					c.oldExact++
				}
				if v.Lower == opt[k] {
					c.exact++
				}
				if w.Lower == opt[k] {
					c.weightedExact++
				}
				if v.Lower > v.UnmarkedLower {
					c.improved++
				}
				oldMin = min(oldMin, v.UnmarkedLower)
				newMin = min(newMin, v.Lower)
			}
			if newMin > oldMin {
				c.improvedMin++
			}
		}
		gen(0, 0)
		if c != tc.want {
			t.Fatal(tc, c)
		}
	}
}

func TestLinkMarkWrap(t *testing.T) {
	r := rand.New(rand.NewPCG(3009, 3912))
	for trial := range 90 {
		m, n := 1+r.IntN(5), 1+r.IntN(4)
		a := make([]int64, m*n)
		for j := range a {
			a[j] = randomWord(r)
		}
		if trial%2 == 0 && m > 1 {
			copy(a[n:], a[:n])
		}
		if trial%7 == 0 {
			clear(a)
		}
		for _, no := range []bool{false, true} {
			opt := boundOracle(a, m, n, no)
			v, err := LinkBoundsWeighted(a, m, n, no)
			if err != nil || len(v) != n {
				t.Fatal(trial, a, v, err)
			}
			for k, p := range v {
				if p.Lower > opt[k] || p.Lower != max(p.UnmarkedLower, p.MarkLower) {
					t.Fatal(trial, a, k, p, opt[k])
				}
			}
		}
	}
}
