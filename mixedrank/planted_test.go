package mixedrank

import (
	"fmatrix/blockstar"
	"fmatrix/internal/sumcases"
	"slices"
	"testing"
)

// A unit diagonal mod 2 proves full rank over the rationals.
// A second check rules out proportional blocks. Neither fact proves
// optimality; the paired independent vectors do that for the rank sum.
func TestRankTwo(t *testing.T) {
	for _, b := range []int{7, 9, 11, 15, 23, 31} {
		n := b * b
		a := sumcases.MixedRankTwo(b)
		seen := make(map[int64]bool, len(a))
		for i, v := range a {
			if v <= 0 || seen[v] || (v%2 == 1) != (i/n == i%n) {
				t.Fatal("family", b, i, v)
			}
			seen[v] = true
		}
		g, e := blockstar.Decompose(a, n, n, b, b, blockstar.Extract{Scale: true})
		if e != nil || len(g.Patterns) != n*n {
			t.Fatal("repeated scaled blocks", b, e, len(g.Patterns))
		}
		d := Shape{n, n, b, b}
		s, _, err := Assign(Project(a), d, Options{Mode: Probe})
		if err != nil || !slices.Equal(s.ByRow, sumcases.RankTwoMask(b)) {
			t.Fatal("mask", b, err)
		}
		z := checkInteger(t, a, d, Options{Mode: Probe})
		expected := 2 * n * (3*b - 4)
		if z.Rank != 4*n || !z.OptimalRank() || z.Fallbacks != 0 || z.Multiplies != expected || z.Additions != expected-n {
			t.Fatal("planted", b, z, expected)
		}

		rows := checkInteger(t, a, d, Options{Mode: RowsOnly})
		cols := checkInteger(t, a, d, Options{Mode: ColsOnly})
		t.Log("b", b, "R", z.Rank, "P", z.Multiplies, "naive", n*n, "one-sided", rows.Rank, cols.Rank, "P", rows.Multiplies, cols.Multiplies)
		if rows.Rank != n*(2+b/2) || cols.Rank != n*(3+b/2) {
			t.Fatal("one-sided ranks", b, rows, cols)
		}
		if b <= 15 {
			// Rearrange block locations as rows and inner positions as columns.
			// Full rank over one field implies full rank over the rationals.
			rearr := make([][]int, n)
			for e := range n {
				rearr[e] = make([]int, n)
				for j := range n {
					rearr[e][j] = int(a[(e/b*b+j/b)*n+(e%b)*b+j%b] % Prime)
				}
			}
			if r := rankOf(rearr); r != n {
				t.Fatal("rearranged rank", b, r, n)
			}
		}
	}
}

func TestIrregular(t *testing.T) {
	for _, b := range []int{11, 15, 23, 31} {
		n := b * b
		d := Shape{n, n, b, b}
		for k := range 5 {
			a, mask := sumcases.IrregularTwo(b, uint64(b*100+k))
			for i, v := range a {
				if v <= 0 || (v%2 == 1) != (i/n == i%n) {
					t.Fatal("diagonal", b, i, v)
				}
			}
			x, q, err := ComponentCut(Project(a), d)
			if err != nil || !slices.Equal(x.ByRow, mask) {
				t.Fatal("assignment", b, k, q, err)
			}
			p, z, err := CompileLifted(a, d, x)
			if err != nil || z.Rank != 4*n || !z.OptimalRank() || z.Fallbacks != 0 || z.Multiplies != 2*n*(3*b-4) || q != z.Multiplies || p.Sparse().Multiplies() != q {
				t.Fatal("counts", b, k, q, z, err)
			}
			values := checkInteger(t, a, d, Options{Mode: Probe})
			if values.Multiplies != q || values.Fallbacks != 0 {
				t.Fatal("probe", b, k, values)
			}
		}
	}
}
