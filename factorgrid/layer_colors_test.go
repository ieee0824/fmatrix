package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLayerColorOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(263, 704))
	cases := 0
	run := func(k, r, s int, w []uint64) {
		a, x, y := crossFixture(rng, k, r, s, w, cases%11, cases%23)
		v, _ := source(a, len(x), len(y))
		p, ok := inspectLayers(v)
		if !ok {
			t.Fatal(k, r, s)
		}
		got, adj, ok := p.orderColors()
		if !ok {
			t.Fatal(k, r, s, w, p.freq)
		}
		want := slices.Clone(w)
		if k == 2*s && want[r] < want[0] {
			slices.Reverse(want)
		}
		swap := k == 6 && r == 3 && want[2] < want[1]
		if swap {
			want[1], want[2] = want[2], want[1]
		}
		if !slices.Equal(got, want) {
			t.Fatal(k, r, s, w, got, want)
		}
		if r >= 2 {
			if len(adj) != r*(k-r) {
				t.Fatal(k, r, s, len(adj))
			}
			dist := 1
			if swap {
				dist = 2
			}
			for _, i := range adj {
				if bits.OnesCount(uint(x[p.left.rep[i]]&^x[p.left.rep[0]])) != dist {
					t.Fatal(k, r, s, i, swap)
				}
			}
		}
		cases++
	}
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			for s := r; s <= k/2; s++ {
				for rep := 0; rep < 4; rep++ {
					w := make([]uint64, r+1)
					for i, q := range rng.Perm(len(w)) {
						w[i] = uint64(q + 1)
					}
					run(k, r, s, w)
				}
			}
		}
	}
	// The false neighbor in J(7,2) has the right frequency. Its
	// secondary count is three, whereas true neighbors have five.
	run(7, 2, 2, []uint64{7, 5, 1})
	for _, q := range [][]uint64{{1, 2, 3, 4}, {4, 3, 2, 1}, {2, 4, 1, 3}, {3, 1, 4, 2}} {
		run(6, 3, 3, q)
	}
	t.Log("ordered kernels", cases)
}
