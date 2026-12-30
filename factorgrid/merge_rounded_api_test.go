package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate every split on the original physical axis. Do not drop
// empty inputs, contract singleton outputs, or use the planner's prices.
func roundedAPIOptimum(rows [][]int64) int {
	d := len(rows[0])
	dp := make([]int, d*d)
	for h := 1; h < d; h++ {
		for l := h - 1; l >= 0; l-- {
			best := maxBandInt
			for k := l + 1; k <= h; k++ {
				best = min(best, dp[l*d+k-1]+dp[k*d+h]+roundedTestPrice(rows, l, k, h))
			}
			dp[l*d+h] = best
		}
	}
	return dp[d-1]
}

func roundedAPIProduct(t *testing.T, p *MergeTree, terms []MergeTerm, m, n int) {
	t.Helper()
	if p.Rows() != m || p.Cols() != n {
		t.Fatalf("wrong shape %dx%d, want %dx%d", p.Rows(), p.Cols(), m, n)
	}
	const width = 3
	values := []int64{-1 << 63, 7, 1<<63 - 1, 0, -37}
	work := make([]int64, p.WorkLen())
	for _, tr := range []bool{false, true} {
		r, d, apply := m, n, p.Mul
		if tr {
			r, d, apply = n, m, p.MulTranspose
		}
		x := make([]int64, d*width)
		y, want := make([]int64, r*width), make([]int64, r*width)
		for i := range x {
			x[i] = values[i%len(values)]
		}
		for i := range y {
			y[i] = -7
		}
		for _, e := range terms {
			i, j := e.Row, e.Col
			if tr {
				i, j = j, i
			}
			for b := range width {
				want[i*width+b] += e.Value * x[j*width+b]
			}
		}
		if err := apply(y, x, width, work); err != nil || !slices.Equal(y, want) {
			t.Fatalf("transpose=%t got %v, %v want %v", tr, y, err, want)
		}
	}
}

func roundedAPICheck(t *testing.T, terms []MergeTerm, m, n int, byRows bool) {
	t.Helper()
	r, d := m, n
	if byRows {
		r, d = n, m
	}
	rows := make([][]int64, r)
	for i := range rows {
		rows[i] = make([]int64, d)
	}
	for _, e := range terms {
		i, j := e.Row, e.Col
		if byRows {
			i, j = j, i
		}
		rows[i][j] = e.Value
	}

	used, kept := make([]bool, d), make([]bool, d)
	nonempty, core, active := 0, 0, 0
	for _, row := range rows {
		count := 0
		for j, v := range row {
			if v != 0 {
				used[j] = true
				count++
			}
		}
		if count > 0 {
			nonempty++
		}
		if count > 1 {
			core += count
			for j, v := range row {
				if v != 0 && !kept[j] {
					kept[j] = true
					active++
				}
			}
		}
	}
	delta := 0
	if byRows {
		delta = nonempty
		for _, v := range used {
			if v {
				delta--
			}
		}
	}
	optimum := roundedAPIOptimum(rows)
	original := slices.Clone(terms)
	const huge = 1 << (bits.UintSize - 2)
	for _, pq := range [][2]int{{1, 1}, {2, 4}, {huge, huge}} {
		P, Q := pq[0], pq[1]
		p, z, err := CompileMergeRounded(terms, m, n, P, Q, MergeSearchOptions{ByRows: byRows})
		if err != nil || p == nil || !slices.Equal(terms, original) {
			t.Fatalf("compile or input preservation failed: %v, %v", err, original)
		}
		if z.Active != active || z.CoreEntries != core || z.Dense != (active > 0 && core == active*r) {
			t.Fatalf("wrong core %+v for %v", z, rows)
		}
		if z.SearchLower > optimum || z.SearchActual < optimum || z.Lower < 0 ||
			z.Lower != z.SearchLower+delta || z.Actual != z.SearchActual+delta ||
			p.Stats().Additions != z.Actual || byRows && p.TransposeStats().Additions != z.SearchActual {
			t.Fatalf("byRows=%t got %+v, optimum %d delta %d for %v", byRows, z, optimum, delta, rows)
		}
		if min(P, Q) >= core && (z.SearchLower != optimum || z.SearchActual != optimum) {
			t.Fatalf("lossless precision got %+v, want %d", z, optimum)
		}
		roundedTestBound(t, active, P, Q, z.SearchLower, z.SearchActual, z.Dense)
		roundedAPIProduct(t, p, original, m, n)
	}
}

func TestRoundedAPIOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(201, 365))
	values := []int64{1, 1, -1, 3, -1 << 63, 1<<63 - 1}
	for sample := range 80 {
		m, n := 1+rng.IntN(9), 1+rng.IntN(9)
		var terms []MergeTerm
		for i := range m {
			if i == 1 && sample%3 == 0 {
				for _, e := range terms {
					terms = append(terms, MergeTerm{1, e.Col, e.Value})
				}
				continue
			}
			for j := range n {
				if rng.IntN(10) >= sample%11 {
					terms = append(terms, MergeTerm{i, j, values[rng.IntN(len(values))]})
				}
			}
		}
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		roundedAPICheck(t, terms, m, n, false)
		roundedAPICheck(t, terms, m, n, true)
	}
}

func TestRoundedAPIValueCount(t *testing.T) {
	for _, precision := range []int{1, 2, 4, 32, 1 << (bits.UintSize - 2)} {
		last, count := -1, uint64(0)
		for n := 0; n <= 512; n++ {
			if v := roundedTestFloor(n, precision); v != last {
				count++
				last = v
			}
			if got := roundedValueCount(n, precision); got != count {
				t.Fatalf("precision %d n %d: got %d want %d", precision, n, got, count)
			}
		}
	}
}

func roundedAPIReject(t *testing.T, terms []MergeTerm, m, n, P, Q int, opt MergeSearchOptions, want error) {
	t.Helper()
	p, z, err := CompileMergeRounded(terms, m, n, P, Q, opt)
	if err != want || p != nil || z != (MergeRoundedStats{}) {
		t.Fatalf("got program=%t stats=%+v err=%v, want nil, zero, %v", p != nil, z, err, want)
	}
}

func TestRoundedAPIBudgets(t *testing.T) {
	// The first two cases have genuine rounding gaps. The transposed
	// program adds one more, then two fewer times than the search tree.
	for _, tc := range []struct {
		rows  [][]int64
		want  MergeRoundedStats
		gates int
	}{
		{
			[][]int64{{0, 1, 1, 0}, {1, 1, 1, 0}, {0, 1, 0, 1}, {1, 1, 0, 1}, {1, 1, 1, 1}},
			MergeRoundedStats{Active: 4, CoreEntries: 14, Lower: 7, Actual: 8, SearchLower: 6, SearchActual: 7, Checks: 1287},
			7,
		},
		{
			[][]int64{{3, 1, 1, 1, 1}, {3, 1, 1, -1, 1}, {3, 1, 1, 1, 3}},
			MergeRoundedStats{Active: 5, CoreEntries: 15, Lower: 5, Actual: 6, SearchLower: 7, SearchActual: 8, Dense: true, Checks: 93},
			11,
		},
		{
			[][]int64{{1}, {1}, {1}},
			MergeRoundedStats{Lower: 2, Actual: 2, Checks: 7},
			1,
		},
		{
			[][]int64{{0, 0}, {0, 0}, {0, 0}},
			MergeRoundedStats{Checks: 5},
			1,
		},
	} {
		m, n := len(tc.rows[0]), len(tc.rows)
		var terms []MergeTerm
		for i, row := range tc.rows {
			for j, v := range row {
				if v != 0 {
					terms = append(terms, MergeTerm{j, i, v})
				}
			}
		}
		opt := MergeSearchOptions{ByRows: true, Gates: tc.gates, Checks: tc.want.Checks}
		p, z, err := CompileMergeRounded(terms, m, n, 1, 1, opt)
		if err != nil || p == nil || z != tc.want {
			t.Fatalf("got %+v, %v want %+v", z, err, tc.want)
		}
		roundedAPIProduct(t, p, terms, m, n)
		opt.Checks--
		roundedAPIReject(t, terms, m, n, 1, 1, opt, ErrMergeLimit)
		if tc.gates > 1 {
			opt.Checks++
			opt.Gates--
			roundedAPIReject(t, terms, m, n, 1, 1, opt, ErrMergeLimit)
		}
	}
}

func TestRoundedAPIErrors(t *testing.T) {
	var opt MergeSearchOptions
	for _, pq := range [][2]int{{0, 1}, {1, 0}, {-1, 1}, {1, -2}, {3, 1}, {1, 6}} {
		roundedAPIReject(t, nil, 1, 1, pq[0], pq[1], opt, ErrShape)
	}
	for _, terms := range [][]MergeTerm{
		{{0, 0, 0}}, {{-1, 0, 1}}, {{0, 2, 1}}, {{1, 1, 1}, {0, 0, 1}, {1, 1, -1}},
	} {
		roundedAPIReject(t, terms, 2, 2, 1, 1, opt, ErrShape)
	}
	roundedAPIReject(t, nil, 0, 1, 1, 1, opt, ErrShape)
	roundedAPIReject(t, nil, 1, linearMax+1, 1, 1, opt, ErrShape)
	roundedAPIReject(t, nil, 1, 1, 1, 1, MergeSearchOptions{Gates: -1}, ErrShape)
	roundedAPIReject(t, []MergeTerm{{0, 0, 2}, {1, 0, 3}}, 2, 1, 1, 1, MergeSearchOptions{Gates: 1}, ErrMergeLimit)

	// The default work limit must stop the search before allocating
	// the tables. Even overriding it cannot remove the size guard.
	wide := make([]MergeTerm, 1<<14+1)
	for j := range wide {
		wide[j] = MergeTerm{0, j, 1}
	}
	roundedAPIReject(t, wide[:2048], 1, 2048, 1, 1, opt, ErrMergeLimit)
	opt.Checks = ^uint64(0)
	roundedAPIReject(t, wide, 1, len(wide), 1, 1, opt, ErrMergeLimit)
}
