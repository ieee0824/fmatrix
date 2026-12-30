package orbit

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestUnitProjectionKey(t *testing.T) {
	values := []int64{math.MinInt64, math.MinInt64 + 1, -3, -2, -1, 0, 1, 2, 3, math.MaxInt64 - 1, math.MaxInt64}
	for _, x := range values {
		for _, y := range values {
			h := 0
			for k := range 2 {
				if unitProjectionKey(x, k) != unitProjectionKey(y, k) {
					h++
				}
			}
			if h != unitCost(x-y) {
				t.Fatal(x, y, h)
			}
		}
	}
}

// Slow lexicographic comparison on complete projected strings. Verify
// the exact number of MSD key accesses by the two neighboring LCPs.
func TestUnitProjectionOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(416138, 782123))
	for trial := range 96 {
		m, n := 1+r.IntN(31), 1+r.IntN(38)
		g := r.IntN(min(m+1, 5))
		var labels []int
		if g > 1 {
			for i := range m {
				labels = append(labels, i%g)
			}
		}
		a := make([]int64, m*n)
		for i := range a {
			switch trial % 4 {
			case 0:
				a[i] = randomWord(r)
			case 1:
				a[i] = int64(r.IntN(3) - 1)
			case 2:
				a[i] = int64(i/n + i%3)
			}
		}
		w, err := prepare(a, m, n, labels, g, Options{Objective: Arithmetic, Search: Refit, NoSigns: trial%3 == 1})
		if err != nil {
			t.Fatal(err)
		}
		q := newUnitProjector(w)
		for range 2 {
			q.normalize(r, r.Uint64())
			q.shuffle(r)
			want := make([]int, n)
			str := make([][]uint64, n+1)
			for col := 1; col <= n; col++ {
				want[col-1] = col
				for _, k := range q.keys {
					str[col] = append(str[col], unitProjectionKey(w.value(k/2, col), k))
				}
			}
			slices.SortStableFunc(want, func(a, b int) int { return slices.Compare(str[a], str[b]) })
			used := 0
			for i, col := range want {
				need := 0
				for _, j := range []int{i - 1, i + 1} {
					if j < 0 || j >= n {
						continue
					}
					k := 0
					for k < len(q.keys) && str[col][k] == str[want[j]][k] {
						k++
					}
					need = max(need, min(k+1, len(q.keys)))
				}
				used += need
			}
			before := q.stats.Keys
			q.refine()
			if !slices.Equal(w.cols[:n], want) || q.stats.Keys-before != uint64(used) {
				t.Fatal(trial, w.cols[:n], want, q.stats.Keys-before, used)
			}
		}
	}
}

func TestUnitProjectionPlans(t *testing.T) {
	r := rand.New(rand.NewPCG(731499, 67230))
	for trial := range 72 {
		m, n := 1+r.IntN(10), 1+r.IntN(10)
		g := r.IntN(min(m+1, 5))
		var labels []int
		if g > 1 {
			for _, j := range r.Perm(m) {
				labels = append(labels, j%g)
			}
		}
		a := make([]int64, m*n)
		star := 0
		for i := range a {
			a[i] = randomWord(r)
			if trial%2 == 0 {
				a[i] = int64(r.IntN(5) - 2)
			}
			star += unitCost(a[i])
		}
		save := slices.Clone(a)
		no := trial%3 == 1
		opt := unitGraph(a, m, n, labels, g, no)
		prev := star
		for _, passes := range []int{1, 2, 4} {
			p, stats, err := CompileUnitProjection(a, m, n, labels, g,
				UnitProjectionOptions{Seed: uint64(trial), NoSigns: no, Passes: passes})
			if err != nil || !slices.Equal(a, save) {
				t.Fatal(trial, err)
			}
			mul, add := p.Operations()
			limit := uint64(n * (passes + 1))
			if stats.Candidates > limit || (n >= 5 && stats.Candidates != limit) ||
				stats.Keys > uint64(passes*2*(m+g)*n) || stats.Filled > stats.Candidates-uint64(n) ||
				stats.Price != mul+add || stats.Price < opt || stats.Price > prev || (n <= 3 && stats.Price != opt) {
				t.Fatal(trial, m, n, passes, stats, opt, prev, mul+add)
			}
			prev = stats.Price
			if passes == 2 {
				_, def, e := CompileUnitProjection(a, m, n, labels, g, UnitProjectionOptions{Seed: uint64(trial), NoSigns: no})
				if e != nil || def != stats {
					t.Fatal(trial, e, stats, def)
				}
			}
			if passes == 4 && trial%6 == 0 {
				clear(a)
				checkPackProduct(t, p, save, r)
			}
		}
	}
	a := []int64{0, 1, 1, 2}
	for _, tc := range []struct{ m, n, g, passes int }{
		{0, 2, 0, 0}, {2, 1, 0, 2}, {2, 2, 2, 2}, {2, 2, 1, -1}, {2, 2, 1, maxElements + 1},
	} {
		p, stats, err := CompileUnitProjection(a, tc.m, tc.n, nil, tc.g, UnitProjectionOptions{Passes: tc.passes})
		if err != ErrShape || p != nil || stats != (UnitProjectionStats{}) {
			t.Fatal(tc, stats, err)
		}
	}
}

func projectionTreePrice(tree []edge) int {
	sum := 0
	for _, e := range tree {
		sum += e.cost
	}
	return sum
}

// The fixed pair in section 3.2 with q=2 has 7 augmented rows.
// Check all 7! orders and all orientation masks on these row IDs.
func TestUnitProjectionMask(t *testing.T) {
	a := []int64{0, 0, 0, 0, 0, 0, -2, -2, -2, -2, 1, 0}
	w, err := prepare(a, 6, 2, nil, 1, Options{Objective: Arithmetic, Search: Refit})
	if err != nil {
		t.Fatal(err)
	}
	q := newUnitProjector(w)
	for i := range w.order {
		w.order[i] = i
	}
	if _, d := w.fit(1, 2); d != 1 {
		t.Fatal("fixed pair", d)
	}
	cost := func() int {
		sum := 0
		for j := range w.order {
			sum += unitCost(w.value(j, 1) - w.value(j, 2))
		}
		return sum
	}
	var count, old, masked int
	var visit func(int)
	visit = func(i int) {
		if i == len(w.order) {
			count++
			w.pickPivots()
			w.orient()
			old += cost()
			for mask := range 8 {
				q.orient(uint64(mask))
				masked += cost()
			}
			return
		}
		for j := i; j < len(w.order); j++ {
			w.order[i], w.order[j] = w.order[j], w.order[i]
			visit(i + 1)
			w.order[i], w.order[j] = w.order[j], w.order[i]
		}
	}
	visit(0)
	if count != 5040 || old*21 != count*52 || masked*21 != count*8*46 {
		t.Fatal(count, old, masked)
	}
}

// Even the union of ordinary Refit candidates from all 5! orders
// misses the mandatory edge (1,2). One projected prefix exposes it.
func TestUnitProjectionBlocked(t *testing.T) {
	const m, n = 4, 10
	a := make([]int64, m*n)
	for i := range m {
		for j := range n {
			a[i*n+j] = int64(10 * (i + 1))
		}
		if i < 2 {
			a[i*n+1]++
		}
		a[i*n+2+2*i] -= 4
		a[i*n+3+2*i] += 4
	}
	for _, no := range []bool{false, true} {
		w, err := prepare(a, m, n, nil, 1, Options{Objective: Arithmetic, Search: Refit, NoSigns: no})
		if err != nil {
			t.Fatal(err)
		}
		q := newUnitProjector(w)
		tree := q.star()
		for i := range w.order {
			w.order[i] = i
		}
		count := 0
		var visit func(int)
		visit = func(i int) {
			if i == len(w.order) {
				count++
				w.pickPivots()
				w.orient()
				candidates := w.near()
				for _, e := range candidates {
					if min(e.u, e.v) == 1 && max(e.u, e.v) == 2 {
						t.Fatal(no, w.order, e)
					}
				}
				tree = overlay(tree, candidates, w.maxEdge(), n)
				return
			}
			for j := i; j < len(w.order); j++ {
				w.order[i], w.order[j] = w.order[j], w.order[i]
				visit(i + 1)
				w.order[i], w.order[j] = w.order[j], w.order[i]
			}
		}
		visit(0)
		opt := unitGraph(a, m, n, nil, 1, no)
		if count != 120 || opt != 35 || projectionTreePrice(tree) != 36 {
			t.Fatal(no, count, opt, tree)
		}
		copy(w.order, []int{4, 0, 1, 2, 3})
		w.pickPivots()
		w.orient()
		copy(q.keys, []int{0, 2, 4, 6, 8, 1, 3, 5, 7, 9})
		q.refine()
		if got := projectionTreePrice(q.augment(tree)); got != opt {
			t.Fatal(no, got, opt)
		}
	}
}
