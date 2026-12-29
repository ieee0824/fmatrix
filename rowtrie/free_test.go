package rowtrie

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

// Keep *labeled* columns, including zeros and duplicates, in the oracle.
// Neither equal-type grouping nor any fixed-order DP is used here.
func exhaustiveOrder(a []int8, m, k int, opt Options) (best Layout, ok bool) {
	p := slices.Clone(a)
	var visit func(int)
	swap := func(j, h int) {
		for r := 0; r < len(p); r += k {
			p[r+j], p[r+h] = p[r+h], p[r+j]
		}
	}
	visit = func(j int) {
		if j == k {
			v, feasible := brute(p, m, k, opt)
			if feasible && (!ok || beats(v, best)) {
				best = v
				ok = true
			}
			return
		}
		for h := j; h < k; h++ {
			swap(j, h)
			visit(j + 1)
			swap(j, h)
		}
	}
	visit(0)
	return
}

func checkFree(t *testing.T, a []int8, m, k int, opt Options) {
	t.Helper()
	want, ok := exhaustiveOrder(a, m, k, opt)
	orig := slices.Clone(a)
	p, l, err := CompileFree(a, m, k, opt, 1<<k)
	if !ok && err == ErrLimit {
		return
	}
	if !ok || err != nil || beats(l, want) || beats(want, l) || l.Multiplies != want.Multiplies || l.DirectAdditions != want.DirectAdditions || !slices.Equal(a, orig) {
		t.Fatalf("A=%v %dx%d %+v: got %+v (%v), want %+v feasible=%v", a, m, k, opt, l, err, want, ok)
	}
	if l.Order != nil {
		if len(l.Order) != k {
			t.Fatal(l)
		}
		perm := slices.Clone(l.Order)
		slices.Sort(perm)
		for j, v := range perm {
			if v != j {
				t.Fatal(l)
			}
		}
	}
	// Recompute the statistics of the particular witness, since tied
	// optimal permutations need not use the same peak or block boundaries.
	ordered := slices.Clone(a)
	for j, col := range l.Order {
		for i := range m {
			ordered[i*k+j] = a[i*k+col]
		}
	}
	left, peak := 0, 0
	for _, b := range l.Blocks {
		c := explicit(ordered, m, k, b.First, b.End)
		if c.Block != b || b.First != left || b.End <= left || (opt.MaxPatterns > 0 && b.Patterns > opt.MaxPatterns) {
			t.Fatal(l, c)
		}
		left = b.End
		peak = max(peak, c.Patterns)
	}
	if left != k || peak != l.PeakPatterns {
		t.Fatal(l)
	}
	checkProgram(t, p, l)
	const n = 3
	rhs := make([]int64, k*n)
	for i := range rhs {
		rhs[i] = int64(uint64(2*i+1) * 0x9e3779b97f4a7c15)
	}
	out := make([]int64, m*n)
	for i := range out {
		out[i] = 101
	}
	if err := p.Mul(out, rhs, n, make([]int64, p.WorkLen(2))); err != nil || !slices.Equal(out, reference(a, rhs, m, k, n)) {
		t.Fatal("original RHS", l, err)
	}
}

func TestFreeExhaustive(t *testing.T) {
	if testing.Short() {
		t.Skip("all labeled permutations and cuts")
	}
	for _, spec := range [][3]int{{3, 4, 2}, {2, 4, 3}} {
		m, k, z := spec[0], spec[1], spec[2]
		a := make([]int8, m*k)
		for {
			checkFree(t, a, m, k, Options{})
			checkFree(t, a, m, k, Options{PerPayloadByte: 1, MaxPatterns: 2})
			i := 0
			for ; i < len(a); i++ {
				if int(a[i])+1 < z {
					a[i]++
					break
				}
				a[i] = 0
			}
			if i == len(a) {
				break
			}
		}
	}
}

func TestFreeWithPrices(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 811))
	for trial := range 144 {
		m, k := 1+rng.IntN(9), 1+rng.IntN(5)
		if trial < 8 {
			k = 6
		}
		a := make([]int8, m*k)
		for j := range k {
			copyCol := -1
			if j != 0 && rng.IntN(3) == 0 {
				copyCol = rng.IntN(j)
			}
			for i := range m {
				x := int8(rng.IntN(5) - 2)
				if copyCol >= 0 {
					x = -a[i*k+copyCol]
				}
				a[i*k+j] = x
			}
		}
		opt := Options{MaxPatterns: rng.IntN(m + 1), PerBlock: uint32(rng.IntN(5)), PerPayloadByte: uint32(rng.IntN(4)), PerIndexByte: uint32(rng.IntN(3)), PerStep: uint32(rng.IntN(4))}
		checkFree(t, a, m, k, opt)
	}
}

func TestTypeBudget(t *testing.T) {
	// Columns 0 and 3 agree only up to a relabeling; 1 interchanges zero
	// and another class, so it cannot be grouped with them. 2 is zero.
	a := []int8{1, 0, 0, 7, 1, 0, 0, 7, 2, 2, 0, 3, 0, 1, 0, 0}
	if _, err := OptimizeFree(a, 4, 4, Options{}, 3); err != ErrBudget {
		t.Fatal(err)
	}
	p, err := OptimizeFree(a, 4, 4, Options{}, 4)
	if err != nil || len(p.Order) != 4 || slices.Index(p.Order, 3) != slices.Index(p.Order, 0)+1 {
		t.Fatal(p, err)
	}
	if _, err := OptimizeFree(a, 4, 4, Options{MaxPatterns: 1}, 4); err != ErrLimit {
		t.Fatal(err)
	}
	if _, err := OptimizeFree(a, 4, 3, Options{}, 4); err != ErrShape {
		t.Fatal(err)
	}
	clear(a)
	if _, err := OptimizeFree(a, 4, 4, Options{}, 0); err != ErrBudget {
		t.Fatal(err)
	}
	if l, err := OptimizeFree(a, 4, 4, Options{}, 1); err != nil || l.Steps != 0 || len(l.Blocks) != 1 {
		t.Fatal(l, err)
	}
	const k = 20001
	v := make([]int8, k*3)
	for j := range k {
		v[j] = int8(1 + j%123)
		v[k+j] = -v[j]
	}
	if l, err := OptimizeFree(v, 3, k, Options{}, 2); err != nil || l.Steps != 2*k || l.Additions != 2*(k-1) {
		t.Fatal(l, err)
	}
}

// Try every pair of positions for repeated columns 0,1, both orders of
// columns 2,3 and all cuts that keep the repeated pair in one block.
func together(a []int8, m int, opt Options) (best Layout, found bool) {
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			for _, rest := range [][2]int{{2, 3}, {3, 2}} {
				p := make([]int8, len(a))
				used := 0
				for x := range 4 {
					c := 0
					if x != i && x != j {
						c = rest[used]
						used++
					}
					for r := range m {
						p[4*r+x] = a[4*r+c]
					}
				}
				v, ok := bruteWhere(p, m, 4, opt, func(bs []Block) bool {
					for _, b := range bs {
						if b.First <= i && j < b.End {
							return true
						}
					}
					return false
				})
				if ok && (!found || beats(v, best)) {
					best = v
					found = true
				}
			}
		}
	}
	return
}

func TestSplittingIsNecessary(t *testing.T) {
	for _, tc := range []struct {
		rows, price, states int
		free, joined        uint64
	}{
		{64, 2, 8, 552, 552}, {65, 2, 12, 557, 558}, {72, 1, 8, 297, 297}, {73, 1, 12, 299, 300},
	} {
		a := []int8{1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 2, 1, 0, 0, 1, 0, 0, 0, 2, 0, 2, 2, 0, 3}
		for len(a) < tc.rows*4 {
			a = append(a, 0, 0, 1, 0)
		}
		opt := Options{PerPayloadByte: uint32(tc.price), MaxPatterns: 5}
		checkFree(t, a, tc.rows, 4, opt)
		if _, err := OptimizeFree(a, tc.rows, 4, opt, tc.states-1); err != ErrBudget {
			t.Fatal(err)
		}
		got, err := OptimizeFree(a, tc.rows, 4, opt, tc.states)
		if err != nil {
			t.Fatal(err)
		}
		best, ok := together(a, tc.rows, opt)
		fixed := uint64(9*tc.price) * uint64(unsafe.Sizeof(term{}))
		if unsafe.Sizeof(block{}) == 32 && (!ok || got.Score-fixed != tc.free || best.Score-fixed != tc.joined) {
			t.Fatal(tc, got, best, ok)
		}
	}
}

// Digit 2 for a type of weight >=3 is a valid last block but cannot
// itself be a closed prefix. Try arbitrary renamed copies and zeros.
func TestFreeLongTypes(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 823))
	for trial := range 32 {
		m := 3 + rng.IntN(14)
		if trial < 12 {
			m += 83
		}
		k := 5
		if trial%10 == 0 {
			k = 6
		}
		a := make([]int8, m*k)
		for i := range m {
			x, y := int8(rng.IntN(4)), int8(rng.IntN(3))
			copy(a[k*i:], []int8{x, y, -x, -y, 3 * x})
			if k == 6 {
				a[k*i+5] = int8(rng.IntN(4))
			}
		}
		checkFree(t, a, m, k, Options{PerStep: 1, PerPayloadByte: 2, MaxPatterns: 3 + rng.IntN(6)})
	}
}
