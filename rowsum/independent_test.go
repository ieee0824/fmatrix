package rowsum

import "testing"

func TestConflictOracle(t *testing.T) {
	o := allFour()
	var peak int64
	for v := range 1 << 16 {
		rows := []int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12}
		a := fromMasks(rows, 4)
		const budget = 1 << 21
		left := int64(budget)
		c, ok := exactConflict(a, false, &left)
		want := o.cost(rows)
		if !ok || c.lower != want || len(c.sums) != want {
			t.Fatal(v, rows, c, ok, left, want)
		}
		checkCircuit(t, c, 4, rows, want)
		peak = max(peak, budget-left)
	}
	t.Logf("all 65536 conflict programs exact, peak budget %d", peak)
}

func TestConflictExamples(t *testing.T) {
	// Both sides of a shared rectangle may need to be nonmaximal.
	for _, q := range []struct {
		rows    []int
		k, want int
	}{
		{[]int{7, 15, 17, 34, 68}, 7, 6},
		{[]int{7, 11, 19, 38, 70}, 7, 7},
		{[]int{3, 5, 11, 21, 31}, 5, 6},
		{[]int{15, 51, 5, 10, 17, 34}, 6, 6},
	} {
		for _, rev := range []bool{false, true} {
			a := fromMasks(q.rows, q.k)
			left := int64(100000)
			c, ok := exactConflict(a, rev, &left)
			if !ok || c.lower != q.want || len(c.sums) != q.want {
				t.Fatal(q, c, ok)
			}
			checkCircuit(t, c, q.k, q.rows, q.want)
		}
	}
}

func TestConflictBudget(t *testing.T) {
	a := fromMasks([]int{7, 7, 7}, 3)
	left := int64(100000)
	c, ok := exactConflict(a, false, &left)
	if !ok || c.lower != 2 {
		t.Fatal(c, ok)
	}
	for lim := int64(0); lim < 100000-left; lim++ {
		l := lim
		if _, ok := exactConflict(a, false, &l); ok || l < 0 {
			t.Fatal("credit", lim, l)
		}
	}
	big := fromMasks([]int{31, 31, 31, 31, 31}, 5)
	left = 100000
	if _, ok := exactConflict(big, false, &left); ok {
		t.Fatal("too many occurrences")
	}
	a.cols = 65
	if _, ok := exactConflict(a, false, &left); ok {
		t.Fatal("mask overflow")
	}
	a = relation{rows: 2, cols: 64, edges: []edge{{0, 0}, {0, 63}, {1, 0}, {1, 63}}}
	if c, ok := exactConflict(a, false, &left); !ok || len(c.sums) != 1 || c.lower != 1 {
		t.Fatal("high bit")
	}
	g := conflict{list: make([]use, 64)}
	if v, ok := g.independent(&left); !ok || v != ^uint64(0) {
		t.Fatal(v, ok)
	}
}
