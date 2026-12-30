package main

import (
	"slices"
	"testing"

	"fmatrix/orbit"
)

// Enumerate all parent functions, discard cycles and allow either sign
// except at the virtual root. Signed parents use one-based column IDs.
func groupAllTrees(n int, noSigns bool) [][]int {
	parent := make([]int, n)
	var all [][]int
	var visit func(int)
	visit = func(v int) {
		if v < n {
			for x := -n; x <= n; x++ {
				if x == v+1 || x == -v-1 || x < 0 && noSigns {
					continue
				}
				parent[v] = x
				visit(v + 1)
			}
			return
		}
		for i := 1; i <= n; i++ {
			x := i
			for h := 0; x != 0 && h < n; h++ {
				x = parent[x-1]
				if x < 0 {
					x = -x
				}
			}
			if x != 0 {
				return
			}
		}
		all = append(all, slices.Clone(parent))
	}
	visit(0)
	return all
}

// For each individual group, try zero and every observed difference
// as the offset. This directly counts nonzero constants and misses.
func groupDirectCost(a []int64, m, n int, labels []int, g, v, parent int) int {
	z := make([]int64, m)
	for i := range z {
		z[i] = a[i*n+v]
		if parent > 0 {
			z[i] -= a[i*n+parent-1]
		} else if parent < 0 {
			z[i] += a[i*n-parent-1]
		}
	}
	cost := 0
	if parent != 0 {
		cost++
	}
	for b := 0; b < g; b++ {
		best := m
		for k := -1; k < m; k++ {
			var c int64
			if k >= 0 {
				if labels[k] != b {
					continue
				}
				c = z[k]
			}
			price := 0
			if c != 0 {
				price++
			}
			for i, x := range z {
				if labels[i] == b && x != c {
					price++
				}
			}
			best = min(best, price)
		}
		cost += 2 * best
	}
	return cost
}

// Enumerate physical row partitions, including splits of identical
// rows. Optimize each sign and tree by full enumeration, not Prim.
func groupEnumerate(a []int64, m, n int, trees [][]int) (int, int) {
	labels := make([]int, m)
	table := make([]int, n*(2*n+1))
	independent := make([]int, len(table))
	for i := range independent {
		independent[i] = 2*m + 2
	}
	minTree := func(prices []int) int {
		best := 2*m*n + 1
		for _, tree := range trees {
			sum := 0
			for v, parent := range tree {
				sum += prices[v*(2*n+1)+n+parent]
			}
			best = min(best, sum)
		}
		return best
	}
	opt := 2*m*n + 1
	var partition func(int, int)
	partition = func(i, g int) {
		if i < m {
			for b := 0; b <= g; b++ {
				labels[i] = b
				partition(i+1, max(g, b+1))
			}
			return
		}
		for v := 0; v < n; v++ {
			for parent := -n; parent <= n; parent++ {
				j := v*(2*n+1) + n + parent
				table[j] = groupDirectCost(a, m, n, labels, g, v, parent)
				independent[j] = min(independent[j], table[j])
			}
		}
		opt = min(opt, minTree(table))
	}
	partition(0, 0)
	return minTree(independent), opt
}

func groupVerify(t *testing.T, a []int64, m, n int, noSigns bool, trees [][]int) orbit.Grouping {
	t.Helper()
	q, err := orbit.GroupBound(a, m, n, noSigns)
	if err != nil {
		t.Fatal(err)
	}
	lb, opt := groupEnumerate(a, m, n, trees)
	if q.EdgeLower != lb || lb > q.Lower || q.Lower > opt || opt > q.Upper ||
		q.Exact != (q.Lower == q.Upper) || q.Groups < 1 || q.Groups > m {
		t.Fatalf("A=%v noSigns=%v bound=%+v edge=%d opt=%d", a, noSigns, q, lb, opt)
	}
	plan, err := orbit.CompileGroups(a, m, n, q.Labels, q.Groups, orbit.Options{
		Search: orbit.Exact, Objective: orbit.Arithmetic, NoSigns: noSigns,
	})
	if err != nil {
		t.Fatal(err)
	}
	mul, add := plan.Operations()
	if mul+add != q.Upper || plan.Stats().Price != q.Upper {
		t.Fatalf("A=%v bound=%+v stats=%+v", a, q, plan.Stats())
	}
	const width = 2
	x, y := make([]int64, n*width), make([]int64, m*width)
	for i := range x {
		x[i] = int64(3*i - 4)
	}
	if err := plan.Mul(y, x, width, make([]int64, plan.WorkLen(width))); err != nil {
		t.Fatal(err)
	}
	for i := range m {
		for j := range width {
			var want int64
			for k := range n {
				want += a[i*n+k] * x[k*width+j]
			}
			if y[i*width+j] != want {
				t.Fatalf("A=%v y[%d,%d]=%d want %d", a, i, j, y[i*width+j], want)
			}
		}
	}
	return q
}

func TestGroupBoundBinary(t *testing.T) {
	for _, noSigns := range []bool{false, true} {
		trees := groupAllTrees(3, noSigns)
		if noSigns && len(trees) != 16 || !noSigns && len(trees) != 49 {
			t.Fatalf("incorrect oracle tree count %d", len(trees))
		}
		exact, raised := 0, 0
		for mask := 0; mask < 512; mask++ {
			a := make([]int64, 9)
			for i := range a {
				a[i] = int64(mask >> i & 1)
			}
			q := groupVerify(t, a, 3, 3, noSigns, trees)
			if q.Exact {
				exact++
			}
			if q.Lower > q.EdgeLower {
				raised++
			}
		}
		t.Logf("3x3 binary noSigns=%v exact=%d raised=%d total=512", noSigns, exact, raised)
	}
}

func TestGroupBoundExamples(t *testing.T) {
	for _, noSigns := range []bool{false, true} {
		for _, c := range []struct {
			a                     []int64
			n, edge, lower, upper int
		}{
			{[]int64{1, 1, 1, 0, 0, 1}, 2, 4, 6, 6},
			{[]int64{1, 1, 1, 1, 1, 0}, 2, 4, 5, 5},
			{[]int64{0, 1, 1, 1, 0, 1, 1, 1, 0}, 3, 6, 8, 10},
		} {
			q := groupVerify(t, c.a, len(c.a)/c.n, c.n, noSigns, groupAllTrees(c.n, noSigns))
			if q.EdgeLower != c.edge || q.Lower != c.lower || q.Upper != c.upper {
				t.Fatalf("example A=%v got %+v", c.a, q)
			}
		}
		// Zero, a self-negative word, and both signs under overflow.
		const low int64 = -1 << 63
		a := []int64{low, low, 0, low, low, 0, 1, -1, low, -1, 1, low}
		groupVerify(t, a, 4, 3, noSigns, groupAllTrees(3, noSigns))
		// A repeated nonzero difference may coexist with a different
		// singleton. No between-column edge can improve this star.
		q := groupVerify(t, []int64{1, 8, 1, 8, 3, 8}, 3, 2, noSigns, groupAllTrees(2, noSigns))
		if !q.Exact || q.Groups != 1 || q.EdgeLower != 6 {
			t.Fatalf("singleton sharing: %+v", q)
		}
	}
}

func TestGroupBoundTypes(t *testing.T) {
	// Reach the radix path and the high-frequency certificate. The
	// three nonzero column types have a signed duplicate and a zero.
	const m, n = 37, 5
	a := make([]int64, m*n)
	for i := range m {
		v := int64(i % 6)
		copy(a[i*n:], []int64{v, v + 1, -v, v % 2, 0})
	}
	for _, noSigns := range []bool{false, true} {
		q, err := orbit.GroupBound(a, m, n, noSigns)
		if err != nil || !q.Exact {
			t.Fatalf("repeated types: %+v err=%v", q, err)
		}
		labels := make([]int, m)
		for i := range labels {
			labels[i] = i % 6
		}
		p, err := orbit.CompileGroups(a, m, n, labels, 6, orbit.Options{
			Search: orbit.Exact, Objective: orbit.Arithmetic, NoSigns: noSigns,
		})
		if err != nil || p.Stats().Price != q.Upper {
			t.Fatalf("repeated type price: %+v err=%v", q, err)
		}
	}
	if _, err := orbit.GroupBound([]int64{0}, 1, 2, false); err != orbit.ErrShape {
		t.Fatalf("short matrix error: %v", err)
	}
	if _, err := orbit.GroupBound(nil, 0, 0, false); err != orbit.ErrShape {
		t.Fatalf("empty matrix error: %v", err)
	}
}
