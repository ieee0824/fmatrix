package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeScheduleRatio(t *testing.T) {
	for _, v := range []struct {
		d    int
		w    []int
		n, r uint64
	}{
		{0, nil, 1, 1}, {1, nil, 1, 1}, {4, []int{maxBandInt}, 1, 1},
		{42, []int{2, 7, 3}, 31, 6}, {42, []int{2, 8, 3}, 61, 12}, {42, []int{2, 9, 3}, 5, 1},
		{4096, []int{3, 2, 2, 8, 18, 3}, 445, 48},
		{65537, []int{4, 3, 4, 5, 8, 16, 3}, 13, 1},
		{1000000, []int{4, 3, 4, 5, 8, 16, 33}, 237, 16},
	} {
		n, r, e := MergeScheduleWorstRatio(v.d, v.w)
		if e != nil || r == 0 || n*v.r != v.n*r {
			t.Fatal(v, n, r, e)
		}
	}
	for _, v := range []struct {
		d int
		w []int
	}{
		{-1, nil}, {0, []int{3}}, {9, nil}, {9, []int{3}}, {9, []int{2, 1, 5}}, {9, []int{3, 3, 2}}, {linearMax + 1, nil},
	} {
		if _, _, e := MergeScheduleWorstRatio(v.d, v.w); e != ErrShape {
			t.Fatal(v, e)
		}
	}
	rng := rand.New(rand.NewPCG(403, 325))
	for trial := range 1600 {
		d := 2 + rng.IntN(linearMax-1)
		var w []int
		for m := d; m > 1; {
			b := min(m, 2+rng.IntN(2+trial%11))
			w = append(w, b)
			m = 1 + (m-1)/b
		}
		n, r, e := MergeScheduleWorstRatio(d, w)
		if e != nil || r == 0 {
			t.Fatal(d, w, e)
		}
		if got, want := exactFraction(n, r), exposureSchedule(d, w); got.Cmp(want) != 0 {
			t.Fatal(d, w, got, want)
		}
	}
}
