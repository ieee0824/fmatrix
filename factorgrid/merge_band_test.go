package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeBandProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(5445, 718629))
	var cases, tight, miss int
	for z := range 195 {
		m, n := 1+rng.IntN(17), 1+rng.IntN(16)
		a := make([]int64, m*n)
		var terms []MergeTerm
		for j := range a {
			if rng.IntN(11) < z%12 {
				continue
			}
			v := int64(1)
			if z%3 == 1 {
				v = []int64{2, -2, 1, -1 << 63, 1<<63 - 1}[rng.IntN(5)]
			}
			a[j] = v
			terms = append(terms, MergeTerm{j / n, j % n, v})
		}
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, tr := range []bool{false, true} {
			opt := MergeOptions{Mode: MergeIntervals, ByRows: tr}
			exact, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			want := exact.Stats()
			lo, hi := -1, linearMax
			for b := 2; b <= max(m, n, 2); b++ {
				cases++
				p, s, e := CompileMergeBand(terms, m, n, b, MergeSearchOptions{ByRows: tr})
				if e != nil {
					t.Fatal(e)
				}
				got := p.Stats()
				if got.Multiplies != want.Multiplies ||
					s.Mandatory > s.Lower || s.Lower > want.Additions || got.Additions < want.Additions ||
					got.Additions > s.Upper || s.Lower < lo || s.Upper > hi ||
					got.Additions != min(s.Costs[0], s.Costs[1], s.Costs[2], s.Costs[3], s.Costs[4]) ||
					s.Costs[1] > s.Upper || s.Width != min(b, s.Active) {
					t.Fatal(z, m, n, tr, b, want, got, s, lo, hi)
				}
				lo, hi = s.Lower, s.Upper
				if lo == got.Additions {
					tight++
				}
				if got.Additions > want.Additions {
					miss++
				}
				if b >= s.Active && (lo != hi || lo != got.Additions) {
					t.Fatal("full band", lo, hi, got)
				}
				if len(terms) > 0 && (b == 2 || b == 4 || b == s.Active) {
					// Scratch size can change with the chosen tree. Do not let
					// its random initialization change later input matrices.
					values := rand.New(rand.NewPCG(uint64(z), uint64(2*b)))
					checkArithmetic(t, a, m, n, values, p)
				}
				if b >= s.Active {
					break
				}
			}
		}
	}
	t.Log("band problems, certified, suboptimal", cases, tight, miss)
	if tight == 0 || miss == 0 {
		t.Fatal("coverage")
	}
}

func TestMergeBandLimits(t *testing.T) {
	terms := []MergeTerm{{0, 0, 1}, {0, 2, -1}, {1, 1, 1}, {1, 2, 1}, {2, 0, 1}}
	for _, bad := range [][]MergeTerm{append(terms, terms[0]), {{3, 1, 2}}, {{0, 0, 0}}, {{0, -1, 1}}} {
		if _, _, err := CompileMergeBand(bad, 3, 3, 2, MergeSearchOptions{}); err != ErrShape {
			t.Fatal(bad, err)
		}
	}
	for _, w := range []int{-1, 0, 1} {
		if _, _, err := CompileMergeBand(terms, 3, 3, w, MergeSearchOptions{}); err != ErrShape {
			t.Fatal(w, err)
		}
	}
	for _, opt := range []MergeSearchOptions{{Gates: 1}, {Checks: 22}, {Checks: 10}} {
		if _, _, err := CompileMergeBand(terms, 3, 3, 2, opt); err != ErrMergeLimit {
			t.Fatal(opt, err)
		}
	}
	for _, w := range []int{2, maxBandInt} {
		if _, s, err := CompileMergeBand(terms, 3, 3, w, MergeSearchOptions{Checks: uint64(11 + 3*min(w, 3)*min(w, 3))}); err != nil || s.Active != 3 {
			t.Fatal(s, err)
		}
	}
}
