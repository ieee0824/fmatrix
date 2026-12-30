package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func verifyMergeStream(t *testing.T, a []int64, m, n int, tr bool) {
	t.Helper()
	s, err := newMergeSource(a, m, n, tr)
	if err != nil {
		t.Fatal(err)
	}
	d := s.leaves
	e, _ := s.nonzeros(len(a))
	z := s.stream()
	last := make([]int, s.outputs+1)
	for h := range d {
		z.advance(h)
		val := func(pos, j int) int64 {
			if j == 0 {
				return 0
			}
			return s.data[pos*s.step+(j-1)*s.stride]
		}
		if z.order[0] != 0 {
			t.Fatal("sentinel")
		}
		for pos := 1; pos < len(z.order); pos++ {
			x, y := z.order[pos-1], z.order[pos]
			i := h
			for i >= 0 && val(i, x) == val(i, y) {
				i--
			}
			if i == -1 && x >= y || i >= 0 && uint64(val(i, x)) > uint64(val(i, y)) {
				t.Fatal("order", tr, s, h, x, y)
			}
			if j := z.mismatch[pos]; j != i+1 || j < last[y] {
				t.Fatal("gap", h, x, y, j, i, last[y])
			}
			last[y] = i + 1
		}
		for l := 0; l < h; l++ {
			total := 0
			for j := h; j > l; j-- {
				for u := l; u <= h; u++ {
					total += z.delta[u*d+j]
				}
				if want := slowMergeSplit(s, l, j, h); total != want {
					t.Fatal("price", tr, s, l, j, h, total, want)
				}
			}
		}
	}
	best, cost, err := s.bestIntervals(len(a))
	plan, v := mergeIntervals(d, s.outputs, e)
	if err != nil || !slices.Equal(plan, best) || cost != v {
		t.Fatal("interval plan", err, best, plan, cost, v)
	}
}

func TestMergeStream(t *testing.T) {
	for k := range 4096 {
		a := make([]int64, 12)
		for i := range a {
			a[i] = int64(k >> i & 1)
		}
		verifyMergeStream(t, a, 3, 4, false)
		verifyMergeStream(t, a, 3, 4, true)
	}
	rng := rand.New(rand.NewPCG(780, 734))
	for i := range 512 {
		m, n := 1+rng.IntN(32), 1+rng.IntN(10)
		a := make([]int64, m*n)
		for j := range a {
			if rng.IntN(10) < i%11 {
				a[j] = []int64{1, 1, 2, -5, -1 << 63, 1<<63 - 1}[rng.IntN(6)]
			}
		}
		verifyMergeStream(t, a, m, n, false)
	}
}
