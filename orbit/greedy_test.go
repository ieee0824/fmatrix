package orbit

import (
	"math/big"
	"math/bits"
	"slices"
	"testing"
)

// A direct oracle: materialize the rows on the supplied signed tree,
// try every subset of unassigned clients, and separately try every
// physical partition and every possible center value in each position.
func greedyTestRows(p *Plan, a []int64) ([][]int64, int) {
	x := make([][]int64, p.m)
	updates := 0
	for i := range x {
		r := a[i*p.n : (i+1)*p.n]
		x[i] = slices.Clone(r)
		for _, e := range p.links {
			if e.parent > 0 {
				x[i][e.column] -= r[e.parent-1]
			}
			if e.parent < 0 {
				x[i][e.column] += r[-e.parent-1]
			}
			if i == 0 && e.parent != 0 {
				updates++
			}
		}
	}
	return x, updates
}

func greedyTestPrice(x [][]int64, labels []int, groups int) int {
	total := 0
	for j := range x[0] {
		for g := range groups {
			best := len(x)
			for k := -1; k < len(x); k++ {
				var center int64
				if k >= 0 {
					center = x[k][j]
				}
				count := 0
				if center != 0 {
					count++
				}
				for i, row := range x {
					if (groups == 1 || labels[i] == g) && row[j] != center {
						count++
					}
				}
				best = min(best, count)
			}
			total += best
		}
	}
	return total
}

func greedyTestOpt(x [][]int64) int {
	labels := make([]int, len(x))
	best := len(x) * len(x[0])
	var visit func(int, int)
	visit = func(i, groups int) {
		if i == len(x) {
			best = min(best, greedyTestPrice(x, labels, groups))
			return
		}
		for g := 0; g <= groups; g++ {
			labels[i] = g
			visit(i+1, max(groups, g+1))
		}
	}
	visit(0, 0)
	return best
}

// All denominators divide m!, tiny in these tests. Only physical
// rows contribute radii. Distances are counted from
// scratch for the original records, independently of greedyDistances.
func greedyTestStars(x [][]int64) (labels []int, groups, lower, price int) {
	m := len(x)
	unit := 1
	for j := 1; j <= m; j++ {
		unit *= j
	}
	fees := make([]int, m+1)
	d := make([][]int, m+1)
	for site := range d {
		d[site] = make([]int, m)
		for j := range x[0] {
			var c int64
			if site != 0 {
				c = x[site-1][j]
			}
			if c != 0 {
				fees[site]++
			}
			for i, row := range x {
				if row[j] != c {
					d[site][i]++
				}
			}
		}
	}
	average := func(site, mask, fee int) int {
		best := int(^uint(0) >> 1)
		for s := mask; s > 0; s = (s - 1) & mask {
			cost := fee
			for b := s; b != 0; b &= b - 1 {
				cost += d[site][bits.TrailingZeros(uint(b))]
			}
			best = min(best, cost*unit/bits.OnesCount(uint(s)))
		}
		return best
	}
	mask := (1 << m) - 1
	for j := 1; j <= m; j++ {
		lower += average(j, mask, 2*fees[j])
	}
	lower = 2 * ((lower + 2*unit - 1) / (2 * unit))
	labels = make([]int, m)
	id := make([]int, m+1)
	for mask != 0 {
		pick, value := -1, 0
		for j, f := range fees {
			if q := average(j, mask, f); pick < 0 || q < value {
				pick, value = j, q
			}
		}
		if id[pick] == 0 {
			groups++
			id[pick] = groups
		}
		price += fees[pick]
		fees[pick] = 0
		for i, v := range d[pick] {
			if mask&(1<<i) != 0 && v*unit <= value {
				price += v
				labels[i] = id[pick] - 1
				mask &^= 1 << i
			}
		}
	}
	if groups == 1 {
		labels = nil
	}
	return
}

func greedyTestCompare(t *testing.T, p *Plan, a []int64) GreedyResult {
	t.Helper()
	x, w := greedyTestRows(p, a)
	labels, groups, lower, raw := greedyTestStars(x)
	best := greedyTestOpt(x)
	upper := greedyTestPrice(x, labels, groups)
	result, err := p.GreedyGroups(a, p.m*p.m)
	if err != nil || result.Groups != groups || !slices.Equal(result.Labels, labels) ||
		(groups == 1 && result.Labels != nil) || result.Lower != lower+w || result.Upper != 2*upper+w ||
		lower > 2*best || best > upper || upper > raw || raw*10000 > best*23371 {
		t.Fatalf("tree=%v a=%v labels=%v groups=%d lower=%d optimum=%d upper=%d raw=%d w=%d result=%+v err=%v",
			p.links, a, labels, groups, lower, best, upper, raw, w, result, err)
	}
	return result
}

func TestGreedyAllTrees(t *testing.T) {
	const m, n = 4, 3
	p := &Plan{m: m, n: n, links: make([]link, n)}
	a := make([]int64, m*n)
	cases, trees := 0, 0
	var rows func(int, int)
	rows = func(i, lo int) {
		if i == m {
			greedyTestCompare(t, p, a)
			cases++
			return
		}
		for v := lo; v < 1<<n; v++ {
			for j := range n {
				a[i*n+j] = int64((v >> j) & 1)
			}
			rows(i+1, v)
		}
	}
	var visit func(int)
	visit = func(j int) {
		if j < n {
			for u := -n; u <= n; u++ {
				if u != j+1 && u != -j-1 {
					p.links[j] = link{column: int32(j), parent: int32(u)}
					visit(j + 1)
				}
			}
			return
		}
		for k := range n {
			i := k + 1
			for h := 0; i != 0 && h < n; h++ {
				i = int(p.links[i-1].parent)
				if i < 0 {
					i = -i
				}
			}
			if i != 0 {
				return
			}
		}
		trees++
		rows(0, 0)
	}
	visit(0)
	if trees != 49 || cases != 16170 {
		t.Fatal(trees, cases)
	}
}

func TestGreedyRepeatedSite(t *testing.T) {
	for _, test := range []struct {
		rows   []string
		labels []int
	}{
		// The last row is already served by zero when it opens as a site.
		{[]string{"1000001", "1001000", "0001001", "1010101", "0001111", "0000101"}, []int{0, 0, 0, 1, 1, 0}},
		// The last row opens twice, with a zero-site assignment in between.
		{[]string{"0101110", "1111101", "0011001", "1011111", "1111111", "1001101"}, []int{1, 0, 1, 0, 0, 0}},
	} {
		p := &Plan{m: len(test.rows), n: len(test.rows[0])}
		for j := range p.n {
			p.links = append(p.links, link{column: int32(j)})
		}
		var a []int64
		for _, r := range test.rows {
			for _, c := range r {
				a = append(a, int64(c-'0'))
			}
		}
		if got := greedyTestCompare(t, p, a); !slices.Equal(got.Labels, test.labels) {
			t.Fatal(got)
		}
	}
}

func TestGreedySignedAndWrapped(t *testing.T) {
	const lo int64 = -1 << 63
	p := &Plan{m: 6, n: 3, links: []link{
		{column: 2, parent: -2}, {column: 1, parent: 1}, {column: 0},
	}}
	a := []int64{
		lo, -1, lo + 1,
		lo, 1, lo,
		lo + 1, 0, lo,
		0, 0, 0,
		-1, lo, lo,
		lo, 1, lo,
	}
	greedyTestCompare(t, p, a)
	greedyTestCompare(t, p, make([]int64, len(a)))
}

func TestGreedyLimits(t *testing.T) {
	a := []int64{0, 0, 0}
	p, err := Compile(a, 3, 1, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{-1, 1, 8} {
		if _, err := p.GreedyGroups(a, limit); err != ErrPairs {
			t.Fatal("pair limit", limit, err)
		}
	}
	for _, limit := range []int{0, 9} {
		got, err := p.GreedyGroups(a, limit)
		if err != nil || got.Labels != nil || got.Groups != 1 || got.Lower != 0 || got.Upper != 0 {
			t.Fatal(got, err)
		}
	}
	if _, err := p.GreedyGroups(a[:2], 9); err != ErrShape {
		t.Fatal(err)
	}
	for _, bad := range []*Plan{nil, {}} {
		if _, err := bad.GreedyGroups(nil, 0); err != ErrShape {
			t.Fatal(err)
		}
	}
	// Check the default and an m*m product beyond signed 32 bits
	// without actually creating the tables.
	for _, m := range []int{2049, 65536} {
		p := &Plan{m: m, n: 1, links: []link{{}}}
		if _, err := p.GreedyGroups(make([]int64, m), 0); err != ErrPairs {
			t.Fatal(m, err)
		}
	}
	s := greedySite{count: 40000, sum: 1000000}
	u := greedySite{count: 39999, sum: 1000000}
	if !s.cheaper(&u) || u.cheaper(&s) {
		t.Fatal("fraction comparison")
	}
}

func TestGreedyFractionBound(t *testing.T) {
	for _, v := range [][]int64{
		{0, 0}, {0, 1}, {0, 2}, {0, 1, 1, 1, 0, 0, 1},
		make([]int64, 1024),
	} {
		var r big.Rat
		for i := 1; i < len(v); i++ {
			if len(v) > 100 {
				v[i] = int64(i*i + 1)
			}
			r.Add(&r, big.NewRat(v[i], int64(i)))
		}
		got := greedyEvenBound(v)
		if got%2 != 0 || big.NewRat(int64(got), 1).Cmp(&r) < 0 ||
			big.NewRat(int64(got-2), 1).Cmp(&r) >= 0 {
			t.Fatal("exact rounding", got, &r)
		}
	}
}

// Exercise the radix path, a nontrivial original grouping and mode
// scratch larger than the small-list sort threshold. Recompiling with
// Arithmetic can only improve on the fixed-tree upper bound.
func TestGreedyCompiledPlan(t *testing.T) {
	const m, n = 37, 11
	a := make([]int64, m*n)
	initial := make([]int, m)
	for i := range m {
		initial[i] = i % 3
		for j := range n {
			a[i*n+j] = int64(i%7 - j + (i*j)%5)
			if j == 1 {
				a[i*n+j] = -a[i*n]
			}
		}
	}
	for _, objective := range []Objective{Residual, Arithmetic} {
		p, err := CompileGroups(a, m, n, initial, 3, Options{Objective: objective, Search: Exact})
		if err != nil {
			t.Fatal(err)
		}
		copyA := slices.Clone(a)
		before := slices.Clone(p.links)
		out, err := p.GreedyGroups(a, 0)
		if err != nil || !slices.Equal(a, copyA) || !slices.Equal(before, p.links) {
			t.Fatal(out, err)
		}
		x, w := greedyTestRows(p, a)
		if out.Lower > out.Upper || out.Upper != 2*greedyTestPrice(x, out.Labels, out.Groups)+w {
			t.Fatal("reprice", out)
		}
		next, err := CompileGroups(a, m, n, out.Labels, out.Groups, Options{Objective: Arithmetic, Search: Exact})
		if err != nil || next.Stats().Price > out.Upper {
			t.Fatal("recompile", out, err)
		}
	}
}

// A lower bound tied to the old tree can exceed the cost of a new
// tree even though both compilations use positive signs throughout.
func TestGreedyFixedTreeScope(t *testing.T) {
	a := []int64{
		0, 1, 1,
		0, 1, 0,
		1, 0, 0,
		1, 0, 0,
	}
	opt := Options{Search: Exact, Objective: Arithmetic, NoSigns: true}
	p, err := CompileGroups(a, 4, 3, nil, 0, opt)
	if err != nil || p.Stats().Price != 9 {
		t.Fatal("initial tree", err)
	}
	row, err := p.GreedyGroups(a, 16)
	if err != nil || row.Lower != 7 || row.Upper != 7 || row.Groups != 2 ||
		!slices.Equal(row.Labels, []int{1, 1, 0, 0}) {
		t.Fatal(row, err)
	}
	q, err := CompileGroups(a, 4, 3, row.Labels, row.Groups, opt)
	if err != nil || q.Stats().Price != 6 {
		t.Fatal("new tree", err)
	}
}
