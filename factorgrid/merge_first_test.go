package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Earliest consumption by direct traversal from the outputs, with
// no child reordering, packing, or algebraic cost formula.
func firstOracle(a tapeGraph) (shared, products, peak, leaves, atoms, reuses int) {
	start := 1 + a.inputs + len(a.products)
	seen := make([]bool, len(a.gates))
	scaled := make([]bool, len(a.products))
	remain := make([]int, len(a.products))
	note := func(x int) {
		if x > a.inputs && x < start {
			remain[x-1-a.inputs]++
		}
	}
	for _, g := range a.gates {
		note(g.x)
		note(g.y)
	}
	for _, x := range a.roots {
		note(x)
	}
	live, k := 0, 0
	var visit func(int)
	visit = func(x int) {
		if x == 0 {
			return
		}
		if x <= a.inputs {
			atoms++
			k++
			return
		}
		if x < start {
			j := x - 1 - a.inputs
			k++
			remain[j]--
			if scaled[j] {
				reuses++
				if remain[j] == 0 {
					live--
				}
			} else {
				atoms++
				scaled[j] = true
				if remain[j] > 0 {
					live++
					products++
				}
			}
			return
		}
		i := x - start
		g := &a.gates[i]
		g.uses--
		if seen[i] {
			reuses++
			k++
			if g.uses == 0 {
				live--
			}
			return
		}
		seen[i] = true
		visit(g.x)
		visit(g.y)
		if g.uses > 0 {
			shared++
			live++
		}
	}
	for _, x := range a.roots {
		k = 0
		visit(x)
		peak = max(peak, live)
		leaves = max(leaves, k)
	}
	return
}

func checkFirst(t *testing.T, a []int64, m, n int, opt MergeOptions, rng *rand.Rand) MergeFirstLayout {
	t.Helper()
	tree, e := CompileMerge(a, m, n, opt)
	if e != nil {
		t.Fatal(e)
	}
	p, e := tree.FirstUse()
	if e != nil {
		t.Fatal(e)
	}
	z := p.Layout()
	h, g, b, r, u, v := firstOracle(unpackTape(&tree.program))
	peak := b
	if u > 0 {
		peak++
	}
	if p.Rows() != m || p.Cols() != n || z.Shared != h || z.SharedProducts != g || z.Live != b || z.Leaves != r || z.Atoms != u || z.Reuses != v ||
		z.Peak != peak || z.Tail > h+g ||
		z.Actions != u+v+h+len(tree.program.out) || len(p.code) != (z.Actions+1)/2 ||
		len(p.ids) != (u-len(p.products))*z.AtomBytes+(v-z.Tail)*z.ReuseBytes ||
		p.DirectWorkLen() != b || p.WorkLen() != p.inputs+b || uint64(p.Stats().IndexBytes+8*p.Stats().Coefficients) >= p.RetainedBytes() {
		t.Fatal(opt, z, h, b, r, u, v)
	}
	for _, tr := range []bool{false, true} {
		ref, actual := tree.stats(tr), p.stats(tr)
		ref.IndexBytes = actual.IndexBytes
		if ref != actual {
			t.Fatal(ref, actual)
		}
	}
	clear(tree.program.constants)
	clear(tree.program.in)
	clear(tree.program.out)
	clear(tree.program.code)
	checkArithmetic(t, a, m, n, rng, p)
	checkFirstDirect(t, a, m, n, rng, p)
	return z
}

func TestMergeFirstBinary(t *testing.T) {
	a := make([]int64, 12)
	rng := rand.New(rand.NewPCG(5882, 300))
	for mask := range 1 << len(a) {
		for j := range a {
			a[j] = int64(mask >> j & 1)
		}
		for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
			checkFirst(t, a, 3, 4, MergeOptions{Mode: mode}, rng)
		}
	}
}
func TestMergeFirstSigned(t *testing.T) {
	rng := rand.New(rand.NewPCG(9882, 68))
	for i := range 210 {
		m, n := 1+rng.IntN(32), 1+rng.IntN(29)
		if i%5 == 0 {
			m = n
		}
		a := make([]int64, m*n)
		for j := range a {
			a[j] = int64(rng.IntN(3) - 1)
			if i%7 == 0 {
				a[j] = int64(rng.Uint64())
			}
			if i%4 == 0 && j >= n && j%n < n-1 {
				a[j] = a[j-n]
			}
		}
		mode := []MergeMode{MergeBalanced, MergePrefix, MergeIntervals, MergeGuarded, MergeWaves, MergeGreedy}[i%6]
		for _, tr := range []bool{false, true} {
			checkFirst(t, a, m, n, MergeOptions{Mode: mode, ByRows: tr}, rng)
		}
	}
}

func TestMergeFirstWidths(t *testing.T) {
	rng := rand.New(rand.NewPCG(996, 208))
	// Distinct two-term outputs, all saved, then used in a different
	// order. A 256-or-larger explicit position must survive packing.
	const h = 259
	a := make([]int64, 4*h)
	for i := range h {
		j := (i + h - 2) % h
		a[2*i], a[2*i+1] = int64(i+1), 1
		a[2*(i+h)], a[2*(i+h)+1] = int64(j+1), 1
	}
	z := checkFirst(t, a, h*2, 2, MergeOptions{}, rng)
	if z.Live != h || z.AtomBytes != 1 || z.ReuseBytes != 2 {
		t.Fatal(z)
	}
	for _, n := range []int{1, 256, 257, 65536, 65537} {
		a := make([]int64, n)
		a[n-1] = 1
		v := checkFirst(t, a, 1, n, MergeOptions{Mode: MergeGuarded}, rng)
		if v.AtomBytes != (bits.Len(uint(n-1))+7)/8 {
			t.Fatal(n, v)
		}
	}
}

func TestMergeFirstWork(t *testing.T) {
	var tree *MergeTree
	if _, err := tree.FirstUse(); err != ErrShape {
		t.Fatal("nil")
	}
	if _, err := new(MergeTree).FirstUse(); err != ErrShape {
		t.Fatal("empty")
	}
	if new(MergeFirst).Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("invalid operands")
	}
	a := []int64{1, 2, 3, 4, 1, 2, 0, 4, 1, 0, 3, 4, 1, 2, 3, 4}
	tree, e := CompileMerge(a, 4, 4, MergeOptions{})
	if e != nil {
		t.Fatal(e)
	}
	p, e := tree.FirstUse()
	if e != nil {
		t.Fatal(e)
	}
	b, y, w := make([]int64, 16), make([]int64, 16), make([]int64, p.WorkLen())
	if n := testing.AllocsPerRun(20, func() {
		if p.Mul(y, b, 4, w) != nil || p.MulTranspose(b, y, 4, w) != nil {
			panic("product")
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}

func checkFirstDirect(t *testing.T, a []int64, m, n int, rng *rand.Rand, p *MergeFirst) {
	t.Helper()
	work := make([]int64, p.DirectWorkLen())
	for i := range work {
		work[i] = int64(rng.Uint64())
	}
	for _, tr := range []bool{false, true} {
		h, d, eval := m, n, p.MulDirect
		if tr {
			h, d, eval = n, m, p.MulTransposeDirect
		}
		k := 3
		y, x := make([]int64, h*k), make([]int64, d*k)
		for i := range x {
			x[i] = int64(rng.Uint64())
		}
		for i := range y {
			y[i] = -1
		}
		want := reference(a, x, m, n, k, tr)
		if eval(y, x, k, work) != nil || !slices.Equal(want, y) {
			t.Fatal("direct", p.Layout(), tr)
		}
		if len(work) > 0 && eval(y, x, k, work[:len(work)-1]) != ErrWork {
			t.Fatal("work")
		}
		if m == n && eval(x, x, k, work) != ErrShape {
			t.Fatal("direct alias")
		}
	}
}

func TestMergeFirstDeferred(t *testing.T) {
	rng := rand.New(rand.NewPCG(112, 5))
	a := []int64{2, 1, 0, 0, 2, 0, 3, 0, 0, 1, 3, 0}
	z := checkFirst(t, a, 3, 4, MergeOptions{Mode: MergePrefix}, rng)
	if z.SharedProducts != 2 || z.Live != 1 || z.Peak != 2 {
		t.Fatal(z)
	}
	// No expression is live between rows. Even arbitrary coefficients
	// require no work array with disjoint operands.
	a = make([]int64, 19*17)
	for i := range a {
		a[i] = int64(i + 2)
	}
	z = checkFirst(t, a, 19, 17, MergeOptions{}, rng)
	if z.AtomBytes != 0 || z.Live != 0 || z.SharedProducts != 0 || z.Peak != 1 {
		t.Fatal(z)
	}
}
