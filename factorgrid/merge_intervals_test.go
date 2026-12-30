package factorgrid

import (
	"math/rand/v2"
	"testing"
)

// Directly compare the restricted vectors for this particular split.
func slowMergeSplit(s mergeSource, l, t, h int) int {
	vals := func(i, j int) int64 { return s.data[i*s.step+j*s.stride] }
	distinct := 0
rows:
	for j := range s.outputs {
		var left, right bool
		for i := l; i <= h; i++ {
			if vals(i, j) == 0 {
				continue
			}
			if i < t {
				left = true
			} else {
				right = true
			}
		}
		if !left || !right {
			continue
		}
		for p := 0; p < j; p++ {
			same := true
			for i := l; i <= h; i++ {
				if vals(i, j) != vals(i, p) {
					same = false
					break
				}
			}
			if same {
				continue rows
			}
		}
		distinct++
	}
	return distinct
}

func checkMergeOptimum(t *testing.T, a []int64, m, n int, byRows bool, rng *rand.Rand) {
	t.Helper()
	opt := MergeOptions{Mode: MergeIntervals, ByRows: byRows}
	s, err := newMergeSource(a, m, n, byRows)
	if err != nil {
		t.Fatal(err)
	}
	d := s.leaves
	e, err := s.nonzeros(len(a))
	if err != nil {
		t.Fatal(err)
	}
	odd := newMergeSweep(d, s.outputs, e)
	for h := range d {
		odd.advance(h)
		for i := 0; i < h; i++ {
			for j := i + 1; j <= h; j++ {
				got := 0
				for u := i; u <= h; u++ {
					for v := j; v <= h; v++ {
						got += odd.delta[u*d+v]
					}
				}
				if want := slowMergeSplit(s, i, j, h); want != got {
					t.Fatal("sweep", i, j, h, s, want, got)
				}
			}
		}
	}
	// All Catalan parenthesizations. No minimization inside recursion.
	var prices func(int, int) []int
	prices = func(lo, hi int) []int {
		if lo+1 == hi {
			return []int{0}
		}
		var p []int
		for j := lo + 1; j < hi; j++ {
			extra := slowMergeSplit(s, lo, j, hi-1)
			left, right := prices(lo, j), prices(j, hi)
			for _, u := range left {
				for _, v := range right {
					p = append(p, u+v+extra)
				}
			}
		}
		return p
	}
	want := len(a)
	all := prices(0, d)
	for _, v := range all {
		want = min(want, v)
	}
	if len(all) != []int{0, 1, 1, 2, 5, 14, 42, 132}[d] {
		t.Fatal("catalan", d, len(all))
	}
	split, got := mergeIntervals(d, s.outputs, e)
	if got != want {
		t.Fatal("optimum", s, got, want)
	}
	f, _, r := mergePrice(a, m, n, opt, split)
	if byRows {
		f = r
	}
	if f != got {
		t.Fatal("reconstructed", s, split, got, f)
	}
	opt.Checks = uint64(len(e) + d + (d*d*d-d)/6)
	checkCompiledMerge(t, a, m, n, opt, split, rng)
	if opt.Checks > 1 {
		opt.Checks--
		if _, err := CompileMerge(a, m, n, opt); err != ErrMergeLimit {
			t.Fatal("checks", err, opt)
		}
	}
}

func TestMergeOptimal(t *testing.T) {
	rng := rand.New(rand.NewPCG(48, 320))
	for trial := range 500 {
		m, n := 1+rng.IntN(7), 1+rng.IntN(7)
		a := make([]int64, m*n)
		for i := range a {
			if rng.IntN(10) < trial%11 {
				a[i] = []int64{1, -5, 7, 1, 1, 1, -1 << 63}[rng.IntN(7)]
			}
		}
		checkMergeOptimum(t, a, m, n, false, rng)
		checkMergeOptimum(t, a, m, n, true, rng)
	}
	if _, err := mergeBudget(linearMax, MergeOptions{Checks: ^uint64(0)}); err != ErrMergeLimit {
		t.Fatal("DP overflow")
	}
}

func TestMergeNonMonotone(t *testing.T) {
	// Unique best boundary moves LEFT after appending a column.
	a := []int64{1, 1, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 1, 0, 1, 1, 1, 1, 0, 1}
	s, _ := newMergeSource(a, 4, 5, false)
	e, _ := s.nonzeros(20)
	split, v := mergeIntervals(5, 4, e)
	if v != 6 || split[3] != 3 || split[4] != 2 {
		t.Fatal(split, v)
	}
}
