package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPeakOrder(t *testing.T) {
	// Column duplicates would reverse this order if counted as
	// separate votes: the first two distinct maxima have fewer
	// physical copies than the last one.
	a := []int64{
		3, 3, 3, 6, 9, 12,
		2, 2, 1, 2, 3, 4,
		1, 1, 2, 4, 6, 8,
		5, 5, 5, 10, 15, 20,
		7, 8, 6, 12, 18, 24,
		1, 1, 1, 2, 3, 4,
	}
	v, _ := source(a, 6, 6)
	order := v.tallOrder()
	if len(order) != 3 || order[0].row != 1 || order[1].row != 2 || order[2].row != 4 {
		t.Fatal(order)
	}
}
func TestTall(t *testing.T) {
	rng := rand.New(rand.NewPCG(192, 11))
	for _, axes := range [][]Axis{{{257, 2}}, {{11, 2}, {13, 2}, {3, 2}}, {{13, 2}, {17, 2}}} {
		for z := range 8 {
			a, m, n := planted(rng, axes, z, z%3)
			d, err := Analyze(a, m, n)
			want := slices.Clone(axes)
			slices.SortStableFunc(want, earlier)
			if err != nil || !slices.Equal(d.Axes, want) {
				t.Fatal(z, want, d.Axes, err)
			}
			checkRun(t, a, m, n, rng)
		}
	}
}
