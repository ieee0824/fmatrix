package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeSparse(t *testing.T) {
	rng := rand.New(rand.NewPCG(76, 547))
	for trial := range 180 {
		m, n := 1+rng.IntN(35), 1+rng.IntN(35)
		a := make([]int64, m*n)
		var terms []MergeTerm
		for i := range a {
			if rng.IntN(12) >= trial%13 {
				continue
			}
			a[i] = []int64{-1 << 63, 1, 1, 1, 1, -5, -1, 2, 1<<63 - 1}[rng.IntN(9)]
			terms = append(terms, MergeTerm{i / n, i % n, a[i]})
		}
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, mode := range []MergeMode{MergePrefix, MergeIntervals, MergeBalanced} {
			for _, tr := range []bool{true, false} {
				opt := MergeOptions{Mode: mode, ByRows: tr}
				dense, err := CompileMerge(a, m, n, opt)
				if err != nil {
					t.Fatal(err)
				}
				raw := slices.Clone(terms)
				p, err := CompileMergeSparse(raw, m, n, opt)
				if err != nil {
					t.Fatal(err)
				}
				clear(raw)
				if p.Stats() != dense.Stats() || p.TransposeStats() != dense.TransposeStats() {
					t.Fatal(trial, opt, p.Stats(), dense.Stats(), p.TransposeStats(), dense.TransposeStats())
				}
				if len(terms) != 0 {
					checkArithmetic(t, a, m, n, rng, p)
				}
				if len(p.program.code) > 1 {
					opt.Gates = len(p.program.code) - 1
					if _, err := CompileMergeSparse(terms, m, n, opt); err != ErrMergeLimit {
						t.Fatal("gates", err)
					}
				}
			}
		}
	}
}

func TestMergeSparseScale(t *testing.T) {
	// The corresponding dense array would require over 32 GiB.
	const n = 65537
	terms := make([]MergeTerm, n+1)
	for i := range n {
		terms[i] = MergeTerm{i, i, 1}
	}
	terms[n] = MergeTerm{17, n - 2, -7}
	// Only 2 leaves and 2 relevant terms in the reduced instance.
	opt := MergeOptions{Mode: MergeIntervals, Checks: 5}
	p, err := CompileMergeSparse(terms, n, n, opt)
	if err != nil {
		t.Fatal(err)
	}
	clear(terms)
	x := make([]int64, n)
	for i := range x {
		x[i] = int64(2*i + 1)
	}
	y := slices.Clone(x)
	y[17] -= 7 * x[n-2]
	if p.Stats().Additions != 1 || p.Stats().Multiplies != 1 {
		t.Fatal(p.Stats())
	}
	if p.Mul(x, x, 1, make([]int64, p.WorkLen())) != nil || !slices.Equal(y, x) {
		t.Fatal("large")
	}
}

func TestMergeSparseErrors(t *testing.T) {
	for _, terms := range [][]MergeTerm{
		{{0, 1, 2}, {0, 1, 3}}, {{0, 0, 0}}, {{0, 2, 1}}, {{2, 0, 1}}, {{-1, 1, 1}}, {{0, -1, 1}},
	} {
		if _, err := CompileMergeSparse(terms, 2, 2, MergeOptions{}); err != ErrShape {
			t.Fatal(terms, err)
		}
	}
	opt := MergeOptions{Mode: MergeIntervals, Checks: 4}
	if _, err := CompileMergeSparse([]MergeTerm{{0, 0, 1}, {0, 1, 3}}, 2, 2, opt); err != ErrMergeLimit {
		t.Fatal("checks", err)
	}
	if _, err := CompileMergeSparse(nil, 2, -2, opt); err != ErrShape {
		t.Fatal("shape", err)
	}
}
