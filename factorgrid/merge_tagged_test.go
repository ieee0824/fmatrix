package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeTagged(t *testing.T) {
	rng := rand.New(rand.NewPCG(365, 17))
	for trial := range 400 {
		d, r := 1+rng.IntN(13), 1+rng.IntN(30)
		a := make([]int64, r*d)
		var e []mergeEntry
		for i := range a {
			if rng.IntN(10) < trial%11 {
				continue
			}
			a[i] = []int64{1, 1, -1, 1<<63 - 1, -1 << 63}[rng.IntN(5)]
			e = append(e, mergeEntry{i % d, i / d, a[i]})
		}
		rng.Shuffle(len(e), func(i, j int) { e[i], e[j] = e[j], e[i] })
		code := make([]int, r)
		const prior = 37
		for y := range code {
			code[y] = -1
		}
		got, cost, last := mergeTagged(d, e, code, prior)
		ref, want := mergeIntervals(d, r, e)
		if !slices.Equal(got, ref) || cost != want || last > prior+len(e) {
			t.Fatal(trial, last, cost, want)
		}
		zero := make([]int64, d)
		for i, v := range code {
			x := a[i*d : (i+1)*d]
			if (v == 0) != slices.Equal(x, zero) || v != 0 && (v <= prior || v > last) {
				t.Fatal(i, v, last, x)
			}
			for j := 0; j < i; j++ {
				if (v == code[j]) != slices.Equal(x, a[j*d:(j+1)*d]) {
					t.Fatal(trial, i, j, a, code)
				}
			}
		}
	}
}
