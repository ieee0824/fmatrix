package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate every free cut choice independently, comparing the set
// of uncut boundaries and the true optimum without guards or RMQ.
func TestMergePeelUnique(t *testing.T) {
	rng := rand.New(rand.NewPCG(8396, 146))
	total := 0
	for trial := range 420 {
		d := 2 + rng.IntN(6)
		r := 3 + rng.IntN(10)
		a := make([]int64, d*r)
		var e []mergeEntry
		for j := range a {
			if rng.IntN(7) < trial%7 {
				continue
			}
			v := int64(1)
			if rng.IntN(13) == 0 {
				v = -7
			}
			a[j] = v
			e = append(e, mergeEntry{j % d, j / d, v})
		}
		_, g := mergeGuards(d, r, e)
		p, seen := peelBoundaries(d, g)
		var visit func(l, h int) int
		visit = func(l, h int) int {
			if h <= l+1 {
				return 0
			}
			answer := -1
			for k := l + 1; k < h; k++ {
				_, _, _, extra := directGuards(a, d, l, k, h)
				if extra != 0 {
					continue
				}
				total++
				got := visit(l, k) | visit(k, h) | 1<<k
				if answer >= 0 && answer != got {
					t.Fatal(a, l, h, k, answer, got)
				}
				answer = got
			}
			return max(0, answer)
		}
		mask := visit(0, d)
		for k := 1; k < d; k++ {
			if (mask>>k&1 != 0) != (p[k] <= 0) {
				t.Fatal(trial, d, k, mask, p, g)
			}
			if p[k] <= 0 {
				seen--
			}
		}
		if seen != 0 {
			t.Fatal(seen)
		}
	}
	t.Log("recursive free cut choices", total)
}

func TestMergePeelOptimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(2399, 461))
	peeled, whole, tight := 0, 0, 0
	for trial := range 360 {
		m, n := 1+rng.IntN(31), 1+rng.IntN(29)
		a := make([]int64, m*n)
		var terms []MergeTerm
		for j := range a {
			if rng.IntN(8) < trial%9 {
				continue
			}
			v := int64(1)
			if trial%2 == 0 {
				v = []int64{-1, 1, 1, -3, 5, 1<<63 - 1, -1 << 63}[rng.IntN(7)]
			}
			a[j] = v
			terms = append(terms, MergeTerm{j / n, j % n, v})
		}
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, tr := range []bool{false, true} {
			opt := MergeOptions{Mode: MergeCores, ByRows: tr}
			dense, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			s, ok := dense.CoreStats()
			if !ok || s.Widest > s.Active || s.Count*2 > s.Active || (s.Count == 0) != (s.Splits == 0) {
				t.Fatal(s)
			}
			opt.Checks = uint64(len(terms)+m+n) + s.Splits
			sparse, err := CompileMergeSparse(terms, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			if s2, ok := sparse.CoreStats(); !ok || s != s2 {
				t.Fatal(s, s2)
			}
			opt.Checks--
			if _, err := CompileMerge(a, m, n, opt); err != ErrMergeLimit {
				t.Fatal("budget", trial, tr, s, err)
			}
			exact, err := CompileMerge(a, m, n, MergeOptions{Mode: MergeIntervals, ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := exact.CoreStats(); ok {
				t.Fatal("unexpected cores")
			}
			for _, z := range []*MergeTree{dense, sparse} {
				if z.Stats() != exact.Stats() || z.TransposeStats() != exact.TransposeStats() {
					t.Fatal(trial, tr, z.Stats(), exact.Stats())
				}
			}
			if len(terms) > 0 {
				checkArithmetic(t, a, m, n, rng, sparse)
			}
			switch {
			case s.Count == 0:
				tight++
			case s.Widest == s.Active:
				whole++
			default:
				peeled++
			}
		}
	}
	t.Log("all free, smaller cores, one full core", tight, peeled, whole)
	if min(tight, peeled, whole) <= 0 {
		t.Fatal("coverage")
	}
}

func TestMergePeelLarge(t *testing.T) {
	const d = 65535
	m := d
	var terms []MergeTerm
	for i := 0; i < d; i += 3 {
		for j, x := range []int64{1, 1, 0, 1, 1, 1, 0, 1, 1} {
			if x > 0 {
				terms = append(terms, MergeTerm{i + j/3, i + j%3, x})
			}
		}
	}
	checks := uint64(d + m + len(terms) + 4*(d/3))
	opt := MergeOptions{Mode: MergeIntervals, Checks: checks}
	if _, err := CompileMergeSparse(terms, m, d, opt); err != ErrMergeLimit {
		t.Fatal(err)
	}
	opt.Mode = MergeCores
	p, err := CompileMergeSparse(terms, m, d, opt)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := p.CoreStats()
	if !ok || s != (MergeCoreStats{d, d / 3, 3, 4 * (d / 3)}) || p.Stats().Additions != d {
		t.Fatal(s, p.Stats())
	}
	x, y := make([]int64, d), make([]int64, d)
	for i := range x {
		x[i] = int64(i+7) * 32767
	}
	for _, v := range terms {
		y[v.Row] += x[v.Col] * v.Value
	}
	if err := p.Mul(x, x, 1, make([]int64, p.WorkLen())); err != nil || !slices.Equal(x, y) {
		t.Fatal(err)
	}
	t.Log("active, cores, width, splits", s, "checks", checks, "stats", p.Stats())
}
