package factorgrid

import (
	"slices"
	"testing"
)

// Every split of the full interval has exactly one extra charge.
// Every proper interval has a free root at its last boundary.
func cyclicObstruction(d int) []MergeTerm {
	e := make([]MergeTerm, 0, 5*(d-1))
	for k := 1; k < d; k++ {
		i := 2 * (k - 1)
		e = append(e, MergeTerm{i, k - 1, 1}, MergeTerm{i, k, 1},
			MergeTerm{i + 1, k - 1, 1}, MergeTerm{i + 1, k, 1}, MergeTerm{i + 1, (k + 1) % d, 2})
	}
	return e
}

func TestMergeExcessLongObstruction(t *testing.T) {
	for _, d := range []int{3, 4, 5, 9, 31, 256, 4097, 65537} {
		if testing.Short() && d > 256 {
			continue
		}
		m := 2 * (d - 1)
		e := cyclicObstruction(d)
		_, z, err := CompileMergeExcess(e, m, d, 0, MergeSearchOptions{})
		if err != ErrMergeExcess || z.Mandatory != m || z.Lower != m+1 {
			t.Fatal(d, z, err)
		}
		p, z, err := CompileMergeExcess(e, m, d, 1, MergeSearchOptions{})
		if err != nil || z.Paid != 1 || z.Lower != m+1 || p.Stats().Additions != m+1 {
			t.Fatal(d, z, err)
		}
		x, y := make([]int64, d), make([]int64, m)
		for k := range x {
			x[k] = int64(k)*12039 - 358
		}
		if err := p.Mul(y, x, 1, make([]int64, p.WorkLen())); err != nil {
			t.Fatal(err)
		}
		for k := 1; k < d; k++ {
			i := 2 * (k - 1)
			if y[i] != x[k-1]+x[k] || y[i+1] != y[i]+2*x[(k+1)%d] {
				t.Fatal(d, k, y[i:i+2])
			}
		}
		if d <= 256 {
			q, err := CompileMergeSparse(e, m, d, MergeOptions{Mode: MergeWaves})
			if err != nil {
				t.Fatal(d, err)
			}
			cores, ok := q.CoreStats()
			if !ok || cores.Widest != d || cores.Count != 1 || q.Stats().Additions != p.Stats().Additions {
				t.Fatal(d, cores)
			}
		} else {
			if _, err := CompileMergeSparse(e, m, d, MergeOptions{Mode: MergeWaves}); err != ErrMergeLimit {
				t.Fatal(d, err)
			}
		}
		t.Log("columns, rows, nnz, updates, optimum", d, m, len(e), z.Updates, z.Lower)
	}
}

// Without occurrence IDs the two scans coincide in both directions.
// Matching the same row across scans matters.
func TestMergeExcessMatching(t *testing.T) {
	var a [2][][4]int
	for j, rows := range [][]string{
		{"00011", "00110", "01100", "01111", "10110"},
		{"00011", "00110", "01100", "01110", "10111"},
	} {
		var e []MergeTerm
		var v []mergeEntry
		for y, row := range rows {
			for i, b := range row {
				if b == '1' {
					e = append(e, MergeTerm{y, i, 1})
					v = append(v, mergeEntry{i, y, 1})
				}
			}
		}
		for r := 0; r < 2; r++ {
			mergeHistory(5, 5, v, r == 1, nil, func(i, k, h int) { a[j] = append(a[j], [4]int{r, i, k, h}) })
		}
		p, s, e1 := CompileMergeExcess(e, 5, 5, 2, MergeSearchOptions{})
		if e1 != nil || p.Stats().Additions != 5+j || s.Mandatory != 4 {
			t.Fatal(j, s, e1)
		}
	}
	if !slices.Equal(a[0], a[1]) {
		t.Fatal(a)
	}
}
