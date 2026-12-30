package mixedrank

import (
	"fmatrix/blockstar"
	"fmatrix/internal/sumcases"
	"math"
	"slices"
	"testing"
)

// Check the actual products on full-rank examples. Every directional
// candidate opposite to its intended assignment is an independent
// extension. Thus no such transfer can improve even the best choice
// of sparse pivots. All intended classes have equal multiplicity.
func TestRepeatedDirections(t *testing.T) {
	for _, tc := range []struct {
		classes                       int
		balanced                      bool
		dense, raw, group, rows, cols int
	}{
		{3, false, 2970, 2700, 2565, 4050, 5076},
		{4, false, 17152, 15744, 14336, 27648, 52224},
		{5, false, 65750, 61000, 53875, 122500, 322000},
		{3, true, 32400, 29808, 28512, 66744, 66744},
	} {
		a, mask, b := sumcases.RepeatedDirections(tc.classes, tc.balanced)
		n := b * b
		d := Shape{n, n, b, b}
		seen := make(map[int64]bool, len(a))
		for i, v := range a {
			if v <= 0 || seen[v] || (v%2 == 1) != (i/n == i%n) || v > math.MaxInt64/int64(n)/128 {
				t.Fatal("entry", tc, i, v)
			}
			seen[v] = true
		}
		graph, er := blockstar.Decompose(a, n, n, b, b, blockstar.Extract{Scale: true})
		if er != nil || len(graph.Patterns) != len(a) {
			t.Fatal("proportional blocks", tc, er)
		}
		proj := Project(a)
		cut, z, err := GroupCut(proj, d)
		if err != nil || !z.Attained || z.Lower != tc.group || z.Floor != z.Lower || !slices.Equal(cut.ByRow, mask) {
			t.Fatal("cut", tc, z, err)
		}
		for _, row := range []bool{true, false} {
			side := make([]bool, n)
			for i := range side {
				side[i] = row
			}
			p, s, er := Compile(proj, d, Split{ByRow: side})
			rank, group := n*(tc.classes+2), tc.rows
			if !row {
				rank, group = tc.classes*b*2+(b-tc.classes)*b*b, tc.cols
			}
			if tc.balanced {
				rank = n * (2 + b/2)
			}
			if er != nil || s.Rank != rank || p.Grouped().Multiplies() != group {
				t.Fatal("one side", tc, row, s, er)
			}
		}

		m, s, err := CompileLifted(a, d, cut)
		if err != nil || s.Multiplies != tc.dense || s.Fallbacks != 0 || m.Sparse().Multiplies() != tc.raw {
			t.Fatal("lift", tc, s, err)
		}
		q := m.Grouped()
		if q.Multiplies() != tc.group || q.Additions() != tc.group-n || q.Merged() != tc.raw-tc.group {
			t.Fatal("group arithmetic", tc, q.Multiplies(), q.Additions(), q.Merged())
		}
		for _, cols := range []int{1, 4} {
			x, y, want := make([]int64, n*cols), make([]int64, n*cols), make([]int64, n*cols)
			for i := range x {
				x[i] = int64((i*i+11*i+3)%29 - 14)
			}
			for j, c := range a {
				for k := range cols {
					want[j/n*cols+k] += c * x[j%n*cols+k]
				}
			}
			if err = q.Mul(y, x, cols, make([]int64, q.WorkLen())); err != nil || !slices.Equal(want, y) {
				t.Fatal("output", tc, cols, err)
			}
		}
		t.Log("n", n, "P", s.Multiplies, "Q", tc.raw, "group", q.Multiplies(), "bytes", m.RetainedBytes(), m.Sparse().RetainedBytes(), q.RetainedBytes())
	}
}
