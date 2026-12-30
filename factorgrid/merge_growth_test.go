package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMergeGrowthCounts(t *testing.T) {
	for _, v := range []struct {
		base, d int
		splits  uint64
		degree  []int
	}{
		{3, 96, 192, []int{3, 3, 3, 4}},
		{4, 96, 293, []int{4, 3, 4, 2}},
		{4, 4096, 12968, []int{4, 3, 4, 5, 8, 3}},
		{4, 65537, 209021, []int{4, 3, 4, 5, 8, 16, 3}},
		{4, 1000000, 3196593, []int{4, 3, 4, 5, 8, 16, 33}},
		{8, 1000000, 11806611, []int{8, 6, 10, 22, 73, 2}},
	} {
		a, err := planGrowth(v.d, v.base, v.splits)
		if err != nil {
			t.Fatal(v, err)
		}
		var got []int
		for _, l := range a.levels {
			got = append(got, l.width)
		}
		if a.splits != v.splits || !slices.Equal(got, v.degree) {
			t.Fatal(v, got, a.splits)
		}
		if _, e := planGrowth(v.d, v.base, v.splits-1); e != ErrMergeLimit {
			t.Fatal(v, e)
		}
	}
	rng := rand.New(rand.NewPCG(401, 701))
	for range 12000 {
		d, w := 2+rng.IntN(linearMax-1), 3+rng.IntN(29)
		a, e := planGrowth(d, w, ^uint64(0))
		if e != nil {
			t.Fatal(d, w, e)
		}
		if a.splits > uint64(d)*uint64(w*w+4*w)/3 {
			t.Fatal(d, w, a.splits)
		}
		for i, l := range a.levels {
			if i == 0 {
				continue
			}
			x := uint64(w) * uint64(l.span)
			y := uint64(l.width)
			if (y-1)*(y-1)<<i >= x || l.width < l.childCount && y*y<<i < x {
				t.Fatal(d, w, l)
			}
		}
	}
}

func TestMergeGrowthArithmetic(t *testing.T) {
	rng := rand.New(rand.NewPCG(401, 111))
	for trial := range 90 {
		d, m, w := 2+rng.IntN(38), 1+rng.IntN(12), 3+rng.IntN(6)
		a, e := testTierInput(rng, d, m, trial)
		widths := []int{w}
		for span, h := w, 1; span < d; h++ {
			b := int(math.Ceil(math.Sqrt(float64(w*span) / math.Exp2(float64(h)))))
			widths = append(widths, b)
			span *= b
		}
		want := denseLevelOptimum(a, d, widths)
		p, z, err := CompileMergeGrowth(e, m, d, w, MergeSearchOptions{})
		// Each nonempty row contributes one root. Empty rows in the
		// random fixture have no local symbols and no root.
		roots := make(map[int]bool)
		for _, x := range e {
			roots[x.Row] = true
		}
		if err != nil || z.Active != d || p.Stats().Additions != want || z.Symbols != len(e)-len(roots)+z.Rows {
			t.Fatal(trial, w, z, err, want)
		}
		checkArithmetic(t, a, m, d, rng, p)
	}
	if _, _, e := CompileMergeGrowth(nil, 1, 1, 2, MergeSearchOptions{}); e != ErrShape {
		t.Fatal(e)
	}
	if _, z, e := CompileMergeGrowth(nil, 3, 4, maxBandInt, MergeSearchOptions{}); e != nil || z.Active != 0 {
		t.Fatal(z, e)
	}
}
