package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Reject splits through any strictly smaller mandatory interval.
func hierarchyOracle(a []int64, d int, h MergeHierarchy) int {
	type block struct{ l, r int }
	var req []block
	var stack []int
	p := 0
	for _, b := range h {
		if b == 0 {
			stack = append(stack, p)
			p++
		} else {
			at := len(stack) - b
			req = append(req, block{stack[at], p})
			stack = stack[:at+1]
		}
	}
	dp := make([]int, d*d)
	for r := 1; r <= d; r++ {
		for l := r - 2; l >= 0; l-- {
			best := len(a) + 1
		splits:
			for i := l + 1; i < r; i++ {
				for _, v := range req {
					if l <= v.l && v.r <= r && (l != v.l || v.r != r) && v.l < i && i < v.r {
						continue splits
					}
				}
				cost := dp[l*d+i-1] + dp[i*d+r-1]
				seen := map[[12]int64]bool{}
				for j := 0; j < len(a); j += d {
					var key [12]int64
					x, y := false, false
					for k := l; k < r; k++ {
						key[k] = a[j+k]
						if key[k] != 0 {
							if k < i {
								x = true
							} else {
								y = true
							}
						}
					}
					if x && y {
						seen[key] = true
					}
				}
				best = min(best, cost+len(seen))
			}
			dp[l*d+r-1] = best
		}
	}
	return dp[d-1]
}

func randomHierarchy(rng *rand.Rand, d int) MergeHierarchy {
	var h MergeHierarchy
	used, open := 0, 0
	for used < d || open > 1 {
		if used < d && (open < 2 || rng.IntN(3) != 0) {
			h = append(h, 0)
			used++
			open++
		} else {
			b := 2 + rng.IntN(open-1)
			h = append(h, b)
			open -= b - 1
		}
	}
	return h
}

func TestMergeHierarchyOptimal(t *testing.T) {
	rng := rand.New(rand.NewPCG(1007, 810))
	for trial := range 600 {
		d, m := 2+rng.IntN(11), 1+rng.IntN(10)
		a, e := testTierInput(rng, d, m, trial)
		h := randomHierarchy(rng, d)
		if trial%4 == 0 {
			v, err := DesignMergeDegreeCover(d, 2+rng.IntN(8))
			if err != nil {
				t.Fatal(err)
			}
			h = v.Hierarchy
		}
		want := hierarchyOracle(a, d, h)
		best := denseLevelOptimum(a, d, []int{d})
		var fee uint64
		for _, b := range h {
			for i := 1; i < b; i++ {
				fee += uint64(i * (b - i))
			}
		}
		tr := trial%2 != 0
		if tr {
			a = make([]int64, len(a))
			for j, x := range e {
				a[x.Col*m+x.Row] = x.Value
				e[j].Row, e[j].Col = x.Col, x.Row
			}
			m, d = d, m
		}
		opt := MergeSearchOptions{ByRows: tr, Checks: uint64(m+d+len(e)) + fee}
		original := slices.Clone(h)
		p, z, err := CompileMergeHierarchy(e, m, d, h, opt)
		if err != nil || !slices.Equal(h, original) || z.Cost != want || z.Splits != fee || z.Groups != len(h)-z.Active || z.Symbols > 2*len(e) {
			t.Fatal(trial, h, z, err, want, fee)
		}
		f, b := p.Stats(), p.TransposeStats()
		if tr {
			f, b = b, f
		}
		if f.Additions != want || want < best || b.Additions > (b.Additions-want+best)*z.Cover {
			t.Fatal(h, z, f, b, best)
		}
		clear(h)
		checkArithmetic(t, a, m, d, rng, p)
		opt.Checks--
		if _, _, err := CompileMergeHierarchy(e, m, d, original, opt); err != ErrMergeLimit {
			t.Fatal("split charge", err)
		}
	}
}

func TestMergeHierarchyErrors(t *testing.T) {
	e := []MergeTerm{{0, 0, 9}, {1, 1, -5}, {1, 4, 5}, {1, 7, 1}}
	opt := MergeSearchOptions{}
	for _, h := range []MergeHierarchy{nil, {0}, {0, 0, 0, 4}, {0, 0, 0, -1}, {0, 0, 1, 0, 3}, {0, 0, 2, 0}} {
		if _, _, err := CompileMergeHierarchy(e, 2, 9, h, opt); err != ErrShape {
			t.Fatal(h, err)
		}
	}
	p, z, err := CompileMergeHierarchy(e, 2, 9, MergeHierarchy{0, 0, 0, 3}, opt)
	if err != nil || z.Active != 3 || z.Cost != 2 || z.Cover != 1 {
		t.Fatal(z, err)
	}
	a := make([]int64, 18)
	for _, v := range e {
		a[9*v.Row+v.Col] = v.Value
	}
	checkArithmetic(t, a, 2, 9, rand.New(rand.NewPCG(811, 540)), p)
	if _, z, e := CompileMergeHierarchy(e[:1], 2, 9, nil, opt); e != nil || z.Active != 0 || z.Cover != 1 {
		t.Fatal(z, e)
	}
	if _, _, err := CompileMergeHierarchy(append(e, e[2]), 2, 9, MergeHierarchy{0, 0, 0, 3}, opt); err != ErrShape {
		t.Fatal(err)
	}
}

func TestMergeHierarchyDeep(t *testing.T) {
	if testing.Short() {
		t.Skip("deep hierarchy")
	}
	const d = 65537
	h := MergeHierarchy{0}
	e := make([]MergeTerm, d)
	for j := range d {
		e[j] = MergeTerm{0, j, 1}
		if j != 0 {
			h = append(h, 0, 2)
		}
	}
	p, z, err := CompileMergeHierarchy(e, 1, d, h, MergeSearchOptions{})
	if err != nil || z.Groups != d-1 || z.Cost != d-1 || z.Rows != d-1 || z.Symbols != 2*(d-1) || z.Cover != d-1 || z.Splits != d-1 {
		t.Fatal(z, err)
	}
	y, x := []int64{-1}, make([]int64, d)
	for i := range x {
		x[i] = 1
	}
	if p.Mul(y, x, 1, make([]int64, p.WorkLen())) != nil || y[0] != d {
		t.Fatal(y)
	}
}
