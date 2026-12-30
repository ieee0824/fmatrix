package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeWaves(t *testing.T) {
	rng := rand.New(rand.NewPCG(8397, 907))
	for trial := range 300 {
		m, n := 1+rng.IntN(39), 1+rng.IntN(40)
		shape := trial % 8
		a := make([]int64, m*n)
		var terms []MergeTerm
		for j := range a {
			if rng.IntN(7) < shape {
				continue
			}
			v := int64(1)
			if trial%3 == 2 {
				v = []int64{-1 << 63, 1, 1, -7, 2, 1<<63 - 1}[rng.IntN(6)]
			}
			a[j] = v
			terms = append(terms, MergeTerm{j / n, j % n, v})
		}
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, tr := range []bool{false, true} {
			opt := MergeOptions{Mode: MergeCores, ByRows: tr}
			original, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			s, _ := original.CoreStats()
			opt.Mode = MergeWaves
			opt.Checks = uint64(m+n+len(terms)) + s.Splits
			dense, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			sparse, err := CompileMergeSparse(terms, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []*MergeTree{dense, sparse} {
				if v, ok := p.CoreStats(); !ok || s != v || p.Stats() != original.Stats() || p.TransposeStats() != original.TransposeStats() {
					t.Fatal(trial, tr, s, v, p.Stats(), original.Stats())
				}
			}
			if len(terms) > 0 {
				checkArithmetic(t, a, m, n, rng, sparse)
			}
		}
	}
}

func TestMergeWavesChain(t *testing.T) {
	// Every step enables exactly one new boundary. The dense matrix is
	// nearly 64 GiB and every output has at least two nonzeros.
	const n = 65537
	const m = 2 * (n - 2)
	terms := make([]MergeTerm, 0, 5*(n-2))
	for i := 0; i < n-2; i++ {
		terms = append(terms, MergeTerm{2 * i, i, 2})
		for j := 0; j < 2; j++ {
			terms = append(terms, MergeTerm{2*i + j, i + 1, 1}, MergeTerm{2*i + j, i + 2, 1})
		}
	}
	opt := MergeOptions{Mode: MergeWaves, Checks: uint64(m + n + len(terms))}
	p, err := CompileMergeSparse(terms, m, n, opt)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := p.CoreStats()
	if !ok || s != (MergeCoreStats{Active: n}) || p.Stats().Additions != m || p.Stats().Multiplies != n-2 {
		t.Fatal(s, p.Stats())
	}
	x, y := make([]int64, n), make([]int64, m)
	for i := range x {
		x[i] = int64(i+1) * 47297
	}
	if err := p.Mul(y, x, 1, make([]int64, p.WorkLen())); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n-2; i++ {
		want := x[i+1] + x[i+2]
		if y[2*i] != want+2*x[i] || y[2*i+1] != want {
			t.Fatal(i)
		}
	}
	t.Log("core, terms, operations", s, len(terms), p.Stats())
}
