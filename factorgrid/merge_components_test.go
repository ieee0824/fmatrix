package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeComponentsChoice(t *testing.T) {
	a := []int64{
		1, 1, 0,
		1, 1, 1,
		0, 2, 2,
		2, 2, 2,
	}
	e := componentTestTerms(a, 3)
	common, err := CompileMergeSparse(e, 4, 3, MergeOptions{Mode: MergeIntervals})
	if err != nil || common.Stats().Additions != 5 {
		t.Fatal(err, common)
	}
	opt := MergeSearchOptions{Checks: uint64(4 + 3 + len(e) + 8), Gates: 7}
	p, z, err := CompileMergeComponents(e, 4, 3, 0, opt)
	want := MergeComponentStats{
		Active: 3, Leaves: 6, Count: 2, Widest: 3, Pairs: 4,
		Width: 3, Factor: 1, Additions: 4, Splits: 8,
	}
	if err != nil || z != want || p.Stats().Additions != 4 || p.Stats().Multiplies != 3 {
		t.Fatal(err, z)
	}
	checkArithmetic(t, a, 4, 3, rand.New(rand.NewPCG(7, 11)), p)
	for _, limit := range []MergeSearchOptions{{Checks: opt.Checks - 1}, {Gates: 6}} {
		if p, _, err := CompileMergeComponents(e, 4, 3, 0, limit); p != nil || err != ErrMergeLimit {
			t.Fatal(limit, err)
		}
	}
	p, z, err = CompileMergeComponents(e, 4, 3, 2, MergeSearchOptions{})
	if err != nil || z.Additions != 5 || z.Splits != 4 || p.Stats().Additions != 5 {
		t.Fatal(z, err)
	}

	// Local compaction changes the phase of a fixed-width grouping.
	// Here b+(c+d) is cheaper than (b+c)+d for the first component.
	other := []int64{
		0, 1, 1, 1,
		0, 0, 1, 1,
		1, 1, 0, 0,
	}
	e = componentTestTerms(other, 4)
	p, z, err = CompileMergeComponents(e, 3, 4, 2, MergeSearchOptions{})
	q, _, e2 := CompileMergeTiers(e, 3, 4, 2, MergeSearchOptions{})
	if err != nil || e2 != nil || z.Count != 2 || z.Additions != 4 ||
		p.Stats().Additions != 4 || q.Stats().Additions != 3 {
		t.Fatal(err, e2, z)
	}
}

func componentTestTerms(a []int64, n int) []MergeTerm {
	var terms []MergeTerm
	for i, x := range a {
		if x != 0 {
			terms = append(terms, MergeTerm{Row: i / n, Col: i % n, Value: x})
		}
	}
	return terms
}

func TestMergeComponentsSharedLeaves(t *testing.T) {
	a := []int64{
		5, 2, 0, 0,
		5, 0, 2, 0,
		5, 2, 0, 0,
		0, 2, 0, 0,
		0, 0, 0, 0,
	}
	e := componentTestTerms(a, 4)
	slices.Reverse(e)
	opt := MergeSearchOptions{Checks: uint64(5 + 4 + len(e)), Gates: 5}
	p, z, err := CompileMergeComponents(e, 5, 4, 0, opt)
	if err != nil || z.Count != 2 || z.Trivial != 2 || z.Pairs != 2 || z.Splits != 0 ||
		z.Active != 3 || z.Leaves != 4 || z.Additions != 2 || p.Stats().Additions != 2 ||
		p.Stats().Multiplies != 3 || p.Stats().Coefficients != 2 || p.TransposeStats().Additions != 3 {
		t.Fatal(z, err)
	}
	checkArithmetic(t, a, 5, 4, rand.New(rand.NewPCG(19, 23)), p)
	opt.Gates--
	if _, _, err := CompileMergeComponents(e, 5, 4, 0, opt); err != ErrMergeLimit {
		t.Fatal(err)
	}

	// The first and third rows connect only through the second.
	// The fourth agrees with the third at two nonconsecutive positions.
	a = []int64{
		3, 5, 0, 0, 0,
		3, 5, 0, 7, 0,
		0, 5, 0, 7, 9,
		0, 5, 0, 0, 9,
		0, 0, 0, 0, 0,
	}
	p, z, err = CompileMergeComponents(componentTestTerms(a, 5), 5, 5, 0, MergeSearchOptions{})
	if err != nil || z.Count != 2 || z.Pairs != 4 || z.Trivial != 1 ||
		z.Active != 4 || z.Leaves != 6 || z.Widest != 4 || z.Splits != 10 {
		t.Fatal(z, err)
	}
	checkArithmetic(t, a, 5, 5, rand.New(rand.NewPCG(19, 29)), p)
}

// The oracle never constructs pairs or wires. Two rows connect iff
// some common interval has identical entries and at least two nonzeros.
func componentTestOverlap(x, y []int64) bool {
	seen := false
	for i, a := range x {
		if a != y[i] {
			seen = false
		} else if a != 0 {
			if seen {
				return true
			}
			seen = true
		}
	}
	return false
}

func componentTestOracle(a []int64, m, n, width int, tr bool) (components, leaves, adds int) {
	d, r := n, m
	if tr {
		d, r = r, d
	}
	rows := make([][]int64, r)
	done := make([]bool, r)
	for i := range r {
		rows[i] = make([]int64, d)
		count := 0
		for j := range d {
			u, v := i, j
			if tr {
				u, v = j, i
			}
			rows[i][j] = a[u*n+v]
			if rows[i][j] != 0 {
				count++
			}
		}
		done[i] = count < 2
	}
	for i := range rows {
		if done[i] {
			continue
		}
		done[i] = true
		group := []int{i}
		for j := 0; j < len(group); j++ {
			for l := range rows {
				if !done[l] && componentTestOverlap(rows[group[j]], rows[l]) {
					done[l] = true
					group = append(group, l)
				}
			}
		}
		var used []int
		for j := range d {
			for _, y := range group {
				if rows[y][j] != 0 {
					used = append(used, j)
					break
				}
			}
		}
		var compact []int64
		for _, y := range group {
			for _, j := range used {
				compact = append(compact, rows[y][j])
			}
		}
		var widths []int
		for q := len(used); q > 1; {
			b := q
			if width != 0 {
				b = min(b, width)
			}
			widths = append(widths, b)
			q = 1 + (q-1)/b
		}
		components++
		leaves += len(used)
		adds += denseLevelOptimum(compact, len(used), widths)
	}
	return
}

func TestMergeComponentsOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(2026, 367))
	for trial := range 140 {
		m, n := 1+rng.IntN(12), 1+rng.IntN(12)
		a := make([]int64, m*n)
		for i := range a {
			if rng.IntN(10) < trial%11 {
				continue
			}
			a[i] = []int64{1, 1, -1, 2, -1 << 63, 1<<63 - 1}[rng.IntN(6)]
		}
		terms := componentTestTerms(a, n)
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		original := slices.Clone(terms)
		for _, tr := range []bool{false, true} {
			opt := MergeSearchOptions{ByRows: tr}
			common, err := CompileMergeSparse(terms, m, n, MergeOptions{ByRows: tr, Mode: MergeIntervals})
			if err != nil {
				t.Fatal(err)
			}
			ref := common.stats(tr)
			exact := -1
			for _, width := range []int{0, 2, 3, 5, maxBandInt} {
				count, leaves, want := componentTestOracle(a, m, n, width, tr)
				p, z, err := CompileMergeComponents(terms, m, n, width, opt)
				if err != nil || !slices.Equal(terms, original) || p.Rows() != m || p.Cols() != n {
					t.Fatal(trial, width, tr, err)
				}
				if width == 0 {
					exact = want
				}
				got := p.stats(tr)
				if z.Count != count || z.Leaves != leaves || z.Additions != want ||
					got.Additions != want || z.Pairs > exact || exact > ref.Additions ||
					want < exact || want > exact*z.Factor || got.Multiplies != ref.Multiplies ||
					p.stats(!tr).Additions-want != common.stats(!tr).Additions-ref.Additions {
					t.Fatal(trial, tr, width, z, got, ref, count, leaves, want, exact)
				}
				if len(terms) > 0 {
					checkArithmetic(t, a, m, n, rng, p)
				}
				opt.Checks = uint64(m+n+len(terms)) + z.Splits
				if _, _, err := CompileMergeComponents(terms, m, n, width, opt); err != nil {
					t.Fatal(trial, err)
				}
				opt.Checks--
				if _, _, err := CompileMergeComponents(terms, m, n, width, opt); err != ErrMergeLimit {
					t.Fatal(trial, err)
				}
				opt.Checks = 0
			}
		}
	}
}

func TestMergeComponentsTrivialAndErrors(t *testing.T) {
	for _, tr := range []bool{false, true} {
		p, z, err := CompileMergeComponents(nil, 2, 3, 0, MergeSearchOptions{ByRows: tr})
		if err != nil || z != (MergeComponentStats{Factor: 1}) || p.WorkLen() != 0 {
			t.Fatal(err, z)
		}
		y := []int64{1, 2}
		x := []int64{3, 4, 5}
		if p.Mul(y, x, 1, nil) != nil || y[0] != 0 || y[1] != 0 ||
			p.MulTranspose(x, y, 1, nil) != nil || x[0] != 0 || x[1] != 0 || x[2] != 0 {
			t.Fatal("zero program")
		}
	}
	for _, width := range []int{-7, 1} {
		if _, _, err := CompileMergeComponents(nil, 2, 2, width, MergeSearchOptions{}); err != ErrShape {
			t.Fatal(width, err)
		}
	}
	for _, e := range [][]MergeTerm{{{0, 0, 1}, {0, 0, 2}}, {{1, 2, 1}}, {{-1, 1, 1}}, {{1, 1, 0}}} {
		if _, _, err := CompileMergeComponents(e, 2, 2, 0, MergeSearchOptions{}); err != ErrShape {
			t.Fatal(e, err)
		}
	}

	const n = 2049
	var terms []MergeTerm
	x := make([]int64, n)
	for j := range n {
		for i := range 2 {
			terms = append(terms, MergeTerm{i, j, 1})
		}
		x[j] = 1
	}
	for _, width := range []int{0, 2, 7, maxBandInt} {
		opt := MergeSearchOptions{Checks: 2 + 3*n, Gates: n - 1}
		p, z, err := CompileMergeComponents(terms, 2, n, width, opt)
		if err != nil || z.Splits != 0 || z.Trivial != 1 || z.Additions != n-1 ||
			p.Stats().Additions != n-1 || p.TransposeStats().Additions != 1 {
			t.Fatal(err, z)
		}
		y := make([]int64, 2)
		if p.Mul(y, x, 1, make([]int64, p.WorkLen())) != nil || y[0] != n || y[1] != n {
			t.Fatal(y)
		}
	}
}
