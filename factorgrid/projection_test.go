package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestInteractionTables(t *testing.T) {
	rng := rand.New(rand.NewPCG(194, 91))
	for _, w := range [][]int{{2}, {2, 3, 2, 4}, {3, 2, 5, 2, 3, 2, 2}} {
		n := 1
		for _, b := range w {
			n *= b
		}
		keys, tab, f := make([]int, n), make([]projection, n), make([]int, n)
		for mask := range 1 << len(w) {
			s, marked := 1, make([]bool, len(w))
			for j, b := range w {
				marked[j] = mask>>j&1 != 0
				if marked[j] {
					s *= b
				}
			}
			for t := range n {
				f[t] = rng.IntN(s + 1)
			}
			labels(w, marked, tab)
			seen := make([]bool, n)
			fun := make([]int, n)
			for x, y := range tab {
				a, b, u, v, z := 0, 0, 1, 1, x
				for j, r := range w {
					if marked[j] {
						a += u * (z % r)
						u *= r
					} else {
						b += v * (z % r)
						v *= r
					}
					z /= r
				}
				key := y.picked + s*y.other
				if y.picked != a || y.other != b || seen[key] {
					t.Fatal("projection", w, mask, x, y)
				}
				seen[key] = true
				fun[x] = f[a]
			}
			want := make([]bool, len(w))
			step := 1
			for j, r := range w {
				for i := range n {
					want[j] = want[j] || fun[i] != fun[i-i/step%r*step]
				}
				step *= r
			}
			active := responsible(w, keys, func(i, j int) bool { return fun[i] != fun[j] })
			if !slices.Equal(active, want) {
				t.Fatal(w, mask, active, want)
			}
		}
	}
}
