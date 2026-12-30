package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Count direct uses on the original binary graph. No flattening,
// ordering, slot assignment, or compiler timestamps enter this oracle.
func borrowOracle(t *testing.T, a tapeGraph, dense []int64, byRows bool) (work, peak, active int) {
	t.Helper()
	nonzero := make([]int, len(a.roots))
	total := 0
	for i, value := range dense {
		if value != 0 {
			j := i / a.inputs
			if byRows {
				j = i % a.inputs
			}
			nonzero[j]++
			total++
		}
	}
	first := a.inputs + len(a.products) + 1
	left := make([]int, first+len(a.gates))
	seen := make([]bool, len(left))
	for _, v := range a.products {
		left[v.src]++
	}
	for _, g := range a.gates {
		left[g.x]++
		left[g.y]++
	}
	for _, v := range a.roots {
		left[v]++
	}
	for _, c := range left[1 : a.inputs+1] {
		if c > 0 {
			active++
		}
	}
	raw, live := active, 0
	var visit func(int)
	visit = func(v int) {
		if v == 0 {
			return
		}
		left[v]--
		if v <= a.inputs {
			if left[v] == 0 {
				raw--
			}
			return
		}
		if seen[v] {
			if left[v] == 0 {
				live--
			}
			return
		}
		seen[v] = true
		if v < first {
			visit(int(a.products[v-a.inputs-1].src))
		} else {
			g := a.gates[v-first]
			visit(g.x)
			visit(g.y)
		}
		if left[v] > 0 {
			live++
		}
	}
	remaining := total
	for i, v := range a.roots {
		visit(v)
		remaining -= nonzero[i]
		if raw+live > min(remaining, (total+active)/2) {
			t.Fatal("live bound", i, raw, live, remaining, total, active)
		}
		peak = max(peak, live)
		work = max(work, raw+live-(len(a.roots)-1-i))
	}
	return
}

func checkBorrow(t *testing.T, a []int64, n, width int, opt MergeOptions, rng *rand.Rand) *MergeBorrow {
	t.Helper()
	tree, err := CompileMerge(a, n, n, opt)
	if err != nil {
		t.Fatal(err)
	}
	p, err := tree.Borrow()
	if err != nil {
		t.Fatal(err)
	}
	w, peak, active := borrowOracle(t, unpackTape(&tree.program), a, opt.ByRows)
	z := p.Layout()
	if w > (n*n-1)/2 {
		t.Fatal("general bound", w, n)
	}
	if p.Rows() != n || p.Cols() != n || p.WorkLen() != w || z.Live != peak || z.Active != active ||
		z.Moves != len(p.moves) || z.Actions != len(p.code) || z.Moves > min(active, w+n-active) {
		t.Fatal("layout", opt, z, p.WorkLen(), w, peak, active)
	}
	// Independently count all arithmetic actions in both interpreters.
	add, rev, scaled, kept, named := 0, 0, 0, 0, 0
	for _, c := range p.code {
		if c&^borrowAdd == borrowOut {
			continue
		}
		if c&borrowAdd != 0 {
			add++
		}
		if c&^borrowAdd == borrowSave {
			named++
			rev++
			continue
		}
		if c&borrowLast == 0 {
			rev++
		}
		if c&borrowScale != 0 {
			scaled++
			if c&borrowKeep != 0 {
				kept++
				rev++
			}
		}
	}
	if add != p.adds || rev != p.revAdds || named != z.Shared || scaled != len(p.coeff) || kept != z.SharedProducts {
		t.Fatal("actions", add, rev, scaled, kept, named, p.Stats(), z)
	}
	for _, tr := range []bool{false, true} {
		want, got := tree.stats(tr), p.stats(tr)
		want.IndexBytes = 4*(z.Actions+scaled) + 8*z.Moves
		if want != got || uint64(got.IndexBytes+8*got.Coefficients) >= p.RetainedBytes() {
			t.Fatal("stats", tr, got, want, p.RetainedBytes())
		}
	}
	clear(tree.program.constants)
	clear(tree.program.in)
	clear(tree.program.out)
	clear(tree.program.code)
	x := make([]int64, n*width)
	scratch := make([]int64, w+1)
	for i := range x {
		x[i] = int64(rng.Uint64())
	}
	for i := range scratch {
		scratch[i] = -77
	}
	for _, tr := range []bool{false, true} {
		inPlace, eval := p.MulInPlace, p.Mul
		if tr {
			inPlace, eval = p.MulTransposeInPlace, p.MulTranspose
		}
		want := reference(a, x, n, n, width, tr)
		y := slices.Clone(x)
		if err := inPlace(y, width, scratch[:w]); err != nil || !slices.Equal(y, want) {
			t.Fatal("in place", opt, n, width, tr, z, err)
		}
		if err := eval(y, x, width, scratch); err != nil || !slices.Equal(y, want) || scratch[w] != -77 {
			t.Fatal("two slices", opt, n, width, tr, z, err)
		}
		copy(y, x)
		if err := eval(y, y, width, scratch); err != nil || !slices.Equal(y, want) || scratch[w] != -77 {
			t.Fatal("alias", opt, n, width, tr, z, err)
		}
		if w > 0 && inPlace(y, width, scratch[:w-1]) != ErrWork {
			t.Fatal("accepted insufficient work")
		}
	}
	return p
}

func TestMergeBorrowBoundary(t *testing.T) {
	rng := rand.New(rand.NewPCG(19, 741))
	for _, tc := range []struct {
		n, work, active, moves int
		a                      []int64
	}{
		{1, 0, 0, 0, []int64{0}},
		{1, 0, 1, 0, []int64{math.MinInt64}},
		{2, 0, 2, 0, []int64{0, 1, 1, 0}},
		{2, 0, 1, 1, []int64{2, 0, 2, 0}},
		{2, 1, 2, 1, []int64{1, 1, 1, 2}},
		// Saving 2*x[0] before releasing x[1] and x[2] would overflow.
		{3, 0, 3, 0, []int64{2, 1, 1, 1, 0, 0, 2, 0, 0}},
		// The initial moves use both an external and an inactive cell.
		{3, 1, 2, 2, []int64{-2, 0, 0, -2, 1, 0, 1, 0, 0}},
	} {
		p := checkBorrow(t, tc.a, tc.n, 4, MergeOptions{}, rng)
		z := p.Layout()
		if p.WorkLen() != tc.work || z.Active != tc.active || z.Moves != tc.moves {
			t.Fatal(tc, z, p.WorkLen())
		}
	}
	const n = 18
	a := make([]int64, n*n)
	for i := range n {
		a[i*n+i%(n/2)] = 2
	}
	p := checkBorrow(t, a, n, 1, MergeOptions{}, rng)
	if p.WorkLen() != 0 || p.Layout().Live != n/2 || p.Layout().SharedProducts != n/2 {
		t.Fatal(p.Layout(), p.WorkLen())
	}
	for i := range a {
		a[i] = int64(i/n + 2)
	}
	p = checkBorrow(t, a, n, 1, MergeOptions{}, rng)
	if p.WorkLen() != n-1 || p.Layout().Live != 0 {
		t.Fatal(p.Layout(), p.WorkLen())
	}
}

func TestMergeBorrowNested(t *testing.T) {
	// Descending prefixes force the live set and the suspended stack to
	// peak at n-2 on separate steps, yet need no external work.
	const n = 97
	a := make([]int64, n*n)
	for i := range n {
		for j := 0; j < n-i; j++ {
			a[i*n+j] = 1
		}
	}
	p := checkBorrow(t, a, n, 2, MergeOptions{Mode: MergePrefix}, rand.New(rand.NewPCG(3, 524)))
	z := p.Layout()
	if p.WorkLen() != 0 || z.Live != n-2 || z.Pending != n-2 || z.Moves != 0 {
		t.Fatal(z, p.WorkLen())
	}
}

// Tight examples for the universal external workspace bound. On even
// sizes the final row reuses pairs in addition to the saved products.
func TestMergeBorrowWorst(t *testing.T) {
	rng := rand.New(rand.NewPCG(71, 408))
	for n := 1; n <= 18; n++ {
		var a []int64
		switch n {
		case 1:
			a = []int64{1}
		case 2:
			a = []int64{1, 1, 1, 2}
		case 3:
			a = []int64{2, 2, 2, 1, 2, 1, 2, 1, 2}
		case 4:
			a = []int64{2, 2, 2, 2, 2, 2, 1, 2, 2, 1, 2, 2, 1, 2, 2, 1}
		default:
			h := (n - 1) / 2
			a = make([]int64, n*n)
			for i := range a {
				r, c := i/n, i%n
				switch {
				case r < h:
					a[i] = int64(2 + r)
				case r < 2*h:
					a[i] = int64(2 + (r+c)%h)
				case r == 2*h:
					a[i] = 1
				default:
					a[i] = int64(2 + c/2%2)
				}
			}
		}
		p := checkBorrow(t, a, n, 2, MergeOptions{Mode: MergeIntervals}, rng)
		if p.WorkLen() != (n*n-1)/2 {
			t.Fatal(n, p.WorkLen(), p.Layout())
		}
	}
}

func TestMergeBorrowSparseCycle(t *testing.T) {
	const n = 1025
	terms := make([]MergeTerm, n)
	x := make([]int64, n)
	for i := range n {
		terms[i] = MergeTerm{Row: i, Col: (i + 1) % n, Value: -3}
		x[i] = int64(i) * 36527
	}
	tree, err := CompileMergeSparse(terms, n, n, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := tree.Borrow()
	if err != nil || p.WorkLen() != 0 {
		t.Fatal(err, p)
	}
	if err := p.MulInPlace(x, 1, nil); err != nil {
		t.Fatal(err)
	}
	for i, v := range x {
		if v != -3*int64((i+1)%n)*36527 {
			t.Fatal("cycle", i, v)
		}
	}
	if err := p.MulTransposeInPlace(x, 1, nil); err != nil {
		t.Fatal(err)
	}
	for i, v := range x {
		if v != 9*int64(i)*36527 {
			t.Fatal("cycle transpose", i, v)
		}
	}
}

func TestMergeBorrowBinary(t *testing.T) {
	rng := rand.New(rand.NewPCG(909, 31))
	a := make([]int64, 9)
	for mask := range 1 << len(a) {
		for i := range a {
			a[i] = int64(mask >> i & 1)
		}
		for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
			for _, byRows := range []bool{false, true} {
				checkBorrow(t, a, 3, 2, MergeOptions{Mode: mode, ByRows: byRows}, rng)
			}
		}
	}
}

func TestMergeBorrowSigned(t *testing.T) {
	rng := rand.New(rand.NewPCG(51, 615))
	alphabet := []int64{0, 0, 0, 1, 1, 2, -1, -7, math.MinInt64, math.MaxInt64}
	modes := []MergeMode{MergeBalanced, MergePrefix, MergeIntervals, MergeGreedy, MergeGuarded, MergeCores, MergeWaves}
	for trial := range 105 {
		n := 1 + rng.IntN(25)
		a := make([]int64, n*n)
		for i := range a {
			a[i] = alphabet[rng.IntN(len(alphabet))]
			if trial%3 == 0 && i >= n && i%n < n-1 {
				a[i] = a[i-n]
			}
			if trial%5 == 0 && i%n == n-1 {
				a[i] = 0
			}
		}
		for _, byRows := range []bool{false, true} {
			checkBorrow(t, a, n, 1+rng.IntN(7), MergeOptions{Mode: modes[trial%len(modes)], ByRows: byRows}, rng)
		}
	}
}

func TestMergeBorrowContract(t *testing.T) {
	var tree *MergeTree
	if _, err := tree.Borrow(); err != ErrShape {
		t.Fatal("nil")
	}
	if _, err := new(MergeTree).Borrow(); err != ErrShape {
		t.Fatal("empty")
	}
	tree, err := CompileMerge([]int64{1, 0}, 1, 2, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tree.Borrow(); err != ErrShape {
		t.Fatal("nonsquare")
	}
	tree, err = CompileMerge([]int64{1, 1, 1, -1}, 2, 2, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := tree.Borrow()
	if err != nil {
		t.Fatal(err)
	}
	x, w := make([]int64, 8), make([]int64, p.WorkLen())
	if new(MergeBorrow).MulInPlace(x, 4, w) != ErrShape || p.MulInPlace(x, 0, w) != ErrShape ||
		p.MulTransposeInPlace(x[1:], 4, w) != ErrShape || p.Mul(x, x[1:], 4, w) != ErrShape {
		t.Fatal("shape")
	}
	if got := testing.AllocsPerRun(20, func() {
		if p.MulInPlace(x, 4, w) != nil || p.MulTransposeInPlace(x, 4, w) != nil {
			panic("in-place arithmetic")
		}
	}); got != 0 {
		t.Fatal("allocations", got)
	}
}
