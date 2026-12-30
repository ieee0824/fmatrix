package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeGreedy(t *testing.T) {
	rng := rand.New(rand.NewPCG(76, 46))
	for trial := range 350 {
		m, n := 1+rng.IntN(28), 1+rng.IntN(28)
		a := make([]int64, m*n)
		nz := true
		for i := range a {
			a[i] = int64(1 + rng.IntN(4))
			if trial%3 == 0 && i > 0 && rng.IntN(3) == 0 {
				a[i] = 0
				nz = false
			}
		}
		for _, tr := range []bool{true, false} {
			opt := MergeOptions{Mode: MergeGreedy, ByRows: tr, Checks: uint64(len(a))}
			p, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			checkArithmetic(t, a, m, n, rng, p)
			if opt.Checks > 1 {
				opt.Checks--
				if _, err := CompileMerge(a, m, n, opt); err != ErrMergeLimit {
					t.Fatal("limit", err)
				}
			}
			best, err := CompileMerge(a, m, n, MergeOptions{Mode: MergeIntervals, ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			l, ok := p.GreedyBound()
			got, want := p.Stats().Additions, best.Stats().Additions
			if ok != nz || l > want || want > got || p.Stats().Multiplies != best.Stats().Multiplies {
				t.Fatal(l, ok, nz, want, got)
			}
			if tr {
				got, want = p.TransposeStats().Additions, best.TransposeStats().Additions
			}
			if ok && got > 2*want {
				t.Fatal(got, want)
			}
		}
	}
}

func TestMergeGreedyTight(t *testing.T) {
	for _, q := range []int{2, 4, 8, 16} {
		var a []int64
		m := (q + 1) * q * q
		for x := 1; x <= q+1; x++ {
			for y := 1; y <= q; y++ {
				for z := 1; z <= q; z++ {
					a = append(a, int64(x), int64(y), int64(z), int64(x))
				}
			}
		}
		for i, mode := range []MergeMode{MergeIntervals, MergeGreedy} {
			p, err := CompileMerge(a, m, 4, MergeOptions{Mode: mode})
			if err != nil {
				t.Fatal(err)
			}
			want := []int{m + 2*q*(q+1), 2*m + q*q}[i]
			if p.Stats().Additions != want {
				t.Fatal(q, mode, p.Stats(), want)
			}
			if l, ok := p.GreedyBound(); i == 1 && (!ok || l != m+q*q) {
				t.Fatal(l, ok)
			}
		}
	}
}
