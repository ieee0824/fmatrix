package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Walk the original binary sums on demand. Count live products as
// well as live sums. Neither reachability masks nor the packed code
// participate in these boundary prices.
func windowReference(a tapeGraph, order []int) []int {
	start := a.inputs + 1
	n := len(a.products) + len(a.gates)
	seen := make([]bool, n)
	remaining := make([]int, n)
	count := func(x int) {
		if x >= start {
			remaining[x-start]++
		}
	}
	for _, g := range a.gates {
		count(g.x)
		count(g.y)
	}
	for _, x := range a.roots {
		count(x)
	}
	live := 0
	var touch func(int)
	touch = func(x int) {
		j := x - start
		if j < 0 {
			return
		}
		remaining[j]--
		if seen[j] {
			if remaining[j] == 0 {
				live--
			}
			return
		}
		seen[j] = true
		if j >= len(a.products) {
			v := a.gates[j-len(a.products)]
			touch(v.x)
			touch(v.y)
		}
		if remaining[j] > 0 {
			live++
		}
	}
	out := make([]int, len(order)+1)
	for i, j := range order {
		touch(a.roots[j])
		out[i+1] = live
	}
	return out
}

func windowPermute(m, d int, visit func([]int)) {
	used := make([]bool, m)
	order := make([]int, m)
	var next func(int)
	next = func(k int) {
		if k == m {
			visit(order)
			return
		}
		for j := max(0, k-d); j <= min(m-1, k+d); j++ {
			if used[j] {
				continue
			}
			used[j] = true
			order[k] = j
			next(k + 1)
			used[j] = false
		}
	}
	next(0)
}

func windowMeasure(a tapeGraph, order []int) (peak int, area, travel uint64) {
	for _, x := range windowReference(a, order) {
		peak = max(peak, x)
		area += uint64(x)
	}
	for i, v := range order {
		travel += uint64(max(i-v, v-i))
	}
	return
}

func checkWindow(t *testing.T, a []int64, m, n int, tr bool, d int, rng *rand.Rand) MergeWindowStats {
	t.Helper()
	tree, e := CompileMerge(a, m, n, MergeOptions{Mode: MergeIntervals, ByRows: tr})
	if e != nil {
		t.Fatal(e)
	}
	g := unpackTape(&tree.program)
	p, z, e := tree.FirstUseWindow(d, 0)
	if e != nil {
		t.Fatal(e)
	}
	base := make([]int, len(g.roots))
	for i := range base {
		base[i] = i
	}
	peak, area, _ := windowMeasure(g, base)
	if z.Initial != peak || z.InitialArea != area {
		t.Fatal("initial", z, peak, area)
	}
	order := p.ExecutionOrder()
	travel := uint64(0)
	windowPermute(len(base), d, func(x []int) {
		h, s, r := windowMeasure(g, x)
		if h < peak || h == peak && (s < area || s == area && r < travel) {
			peak, area, travel = h, s, r
		}
	})
	moved := 0
	for i, j := range order {
		if max(i-j, j-i) > d {
			t.Fatal("radius", d, i, j)
		}
		if i != j {
			moved++
		}
	}
	h, s, r := windowMeasure(g, order)
	if h != peak || s != area || r != travel || peak != z.Peak || area != z.Area || travel != z.Travel ||
		moved != z.Moved || z.Peak != p.DirectWorkLen() || z.OrderBytes != len(p.move) ||
		(z.OrderBytes == 0) != (z.Moved == 0) {
		t.Fatal("optimum", m, n, tr, d, order, z, peak, area, travel, h, s, r)
	}
	slices.Sort(order)
	if !slices.Equal(base, order) {
		t.Fatal("permutation", order)
	}
	checkArithmetic(t, a, m, n, rng, p)
	checkFirstDirect(t, a, m, n, rng, p)
	return z
}

func TestMergeWindowOrders(t *testing.T) {
	rng := rand.New(rand.NewPCG(451, 26))
	for i := range 92 {
		m, n := 3+rng.IntN(5), 2+rng.IntN(6)
		a := make([]int64, m*n)
		for j := range a {
			a[j] = []int64{0, 0, 1, 1, 1, -3, 5}[rng.IntN(7)]
			if i%4 == 1 {
				a[j] = int64(rng.IntN(2))
			}
		}
		for _, tr := range []bool{false, true} {
			for _, d := range []int{0, 1, 2, 3, 6} {
				checkWindow(t, a, m, n, tr, d, rng)
			}
		}
	}
}

func TestMergeWindowExample(t *testing.T) {
	a := []int64{1, 1, 0, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0, 1, 1}
	z := checkWindow(t, a, 4, 4, false, 1, rand.New(rand.NewPCG(78, 109)))
	if z.Initial != 2 || z.InitialArea != 4 || z.Peak != 1 || z.Area != 2 || z.Travel != 2 ||
		z.Moved != 2 || z.OrderBytes != 2 {
		t.Fatal(z)
	}
}

func TestMergeWindowBudget(t *testing.T) {
	const m, n = 9, 3
	a := make([]int64, m*n)
	for i := range m {
		if i < 4 {
			a[i*n+i%2] = 1
		}
		a[i*n+2] = 1
	}
	tree, e := CompileMerge(a, m, n, MergeOptions{})
	if e != nil {
		t.Fatal(e)
	}
	for _, d := range []int{1, 2, 7, 8, 99} {
		p, z, e := tree.FirstUseWindow(d, 1<<34)
		if e != nil {
			t.Fatal(e)
		}
		if z.Radius != min(8, d) || z.Peak != 1 || z.Travel == 0 {
			t.Fatal(z)
		}
		if z.Radius <= 7 && z.OrderBytes != 5 || z.Radius == 8 && z.OrderBytes != 9 {
			t.Fatal(z)
		}
		checkArithmetic(t, a, m, n, rand.New(rand.NewPCG(56, 875)), p)
		if q, v, e := tree.FirstUseWindow(d, z.Checks-1); q != nil || e != ErrMergeLimit || v != (MergeWindowStats{}) {
			t.Fatal(d, v, e)
		}
	}
	if _, _, err := tree.FirstUseWindow(-1, 0); err != ErrShape {
		t.Fatal(err)
	}
	if _, _, err := new(MergeTree).FirstUseWindow(1, 0); err != ErrShape {
		t.Fatal(err)
	}
	bad := &MergeTree{program: linearProgram{in: []uint32{0}, out: make([]uint32, 128)}}
	if _, _, err := bad.FirstUseWindow(15, 1<<60); err != ErrMergeLimit {
		t.Fatal(err)
	}
	if _, _, err := bad.FirstUseWindow(maxBandInt, 1<<60); err != ErrMergeLimit {
		t.Fatal(err)
	}
}

func TestMergeWindowTransform(t *testing.T) {
	rng := rand.New(rand.NewPCG(1101, 391))
	count := 0
	for trial := range 36 {
		m, n := 11+rng.IntN(30), 8+rng.IntN(36)
		a := make([]int64, m*n)
		for i := range a {
			a[i] = int64(rng.IntN(3+(trial&1)) - 1)
		}
		p, err := CompileMerge(a, m, n, MergeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		g := unpackTape(&p.program)
		e := g.windowEvents()
		for d := 1; d <= 5; d++ {
			s := makeWindowStates(d, windowCount(d))
			exact, batch := make([]int32, s.count), make([]int32, s.count)
			hist := make([]int32, 1<<(2*d))
			for k := 0; k <= m; k++ {
				e.price(k, d, s.masks, exact, nil)
				e.price(k, d, s.masks, batch, hist)
				if !slices.Equal(exact, batch) || int(exact[0]) != e.buckets[k].base {
					t.Fatal(trial, m, n, d, k, exact, batch)
				}
				count += s.count
			}
		}
	}
	t.Log(count, "boundary states")
}

func TestMergeWindowTieBreak(t *testing.T) {
	// A smaller prefix peak can be immaterial once a later peak is forced.
	edges := [][2]int{{0, 2}, {0, 3}, {0, 4}, {0, 5}, {1, 5}, {3, 4}, {3, 5}, {4, 5}}
	a := make([]int64, 6*len(edges))
	for i, e := range edges {
		for _, v := range e {
			a[v*len(edges)+i] = 2
		}
	}
	z := checkWindow(t, a, 6, len(edges), false, 1, rand.New(rand.NewPCG(48, 961)))
	if z.Peak != 5 || z.Area != 18 || z.Travel != 4 {
		t.Fatal(z)
	}
}
