package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Test the multiset of events itself, not just its final query results.
// Compare all earlier-priority histories by explicit backward scanning.
func slowMergeEvents(s mergeSource, reverse bool) map[[3]int]int {
	d, n := s.leaves, s.outputs
	get := func(i, j int) int64 {
		if reverse {
			i = d - 1 - i
		}
		return s.data[i*s.step+j*s.stride]
	}
	next := make([]int, n)
	events := make(map[[3]int]int)
	for a := range d {
		for j := range n {
			k := a + 1
			for k < d && get(k, j) == 0 {
				k++
			}
			next[j] = k
		}
		for j, b := range next {
			if get(a, j) == 0 {
				continue
			}
			c := a
			for k, w := range next {
				if get(a, k) == 0 || w < b || w == b && k >= j {
					continue
				}
				h := a
				for h >= 0 && get(h, j) == get(h, k) {
					h--
				}
				c = min(c, h)
			}
			if c >= 0 {
				events[[3]int{a, c, b}]++
			}
		}
	}
	return events
}
func checkMergeEvents(t *testing.T, a []int64, m, n int, rng *rand.Rand) {
	t.Helper()
	s, err := newMergeSource(a, m, n, false)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.nonzeros(len(a))
	if err != nil {
		t.Fatal(err)
	}
	if len(e) > 0 {
		if _, err := s.nonzeros(len(e) - 1); err != ErrMergeLimit {
			t.Fatal("short")
		}
	}
	rng.Shuffle(len(e), func(i, j int) { e[i], e[j] = e[j], e[i] })
	original := slices.Clone(e)
	for _, reverse := range []bool{false, true} {
		want := slowMergeEvents(s, reverse)
		mergeEvents(n, m, e, reverse, func(i, c, b int) {
			if c < 0 {
				return
			}
			want[[3]int{i, c, b}]--
		})
		if !slices.Equal(e, original) {
			t.Fatal("events changed inputs")
		}
		for k, z := range want {
			if z != 0 {
				t.Fatal(m, n, reverse, k, z, a)
			}
		}
	}
}

func TestMergeEvents(t *testing.T) {
	rng := rand.New(rand.NewPCG(682, 488))
	for _, d := range [][2]int{{4, 3}, {3, 4}, {1, 1}, {2, 5}} {
		m, n := d[0], d[1]
		a := make([]int64, m*n)
		for x := 0; x < 1<<len(a); x++ {
			for i := range a {
				a[i] = int64(x >> i & 1)
			}
			checkMergeEvents(t, a, m, n, rng)
		}
	}
	for trial := range 300 {
		m, n := 1+rng.IntN(40), 1+rng.IntN(21)
		a := make([]int64, m*n)
		for i := range a {
			if rng.IntN(7) <= trial%7 {
				a[i] = []int64{1, 1, 1, -2, 1<<63 - 1, -1 << 63}[rng.IntN(6)]
			}
		}
		checkMergeEvents(t, a, m, n, rng)
	}
}
