package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestUnequalFrames(t *testing.T) {
	rng := rand.New(rand.NewPCG(264, 311))
	cases, cells := 0, 0
	for k := 2; k <= 11; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				for rep := 0; rep < 2; rep++ {
					w := make([]uint64, min(r, s)+1)
					for i, q := range rng.Perm(len(w)) {
						w[i] = uint64(q + 1)
					}
					a, x, y := crossFixture(rng, k, r, s, w, cases%13, cases%19)
					v, _ := source(a, len(x), len(y))
					p, ok := inspectLayers(v)
					if !ok {
						t.Fatal(k, r, s)
					}
					weights, adj, ok := p.orderColors()
					if !ok {
						t.Fatal(k, r, s, w)
					}
					row, col := p.recoverRanks(weights, adj)
					if row == nil || col == nil {
						t.Fatal(k, r, s, w, weights)
					}
					left, right := layerMasks(k, min(r, s)), layerMasks(k, max(r, s))
					for i, u := range row {
						for j, b := range col {
							d := min(r, s) - bits.OnesCount(uint(left[u]&right[b]))
							if p.value(i, j) != weights[d] {
								t.Fatal(k, r, s, w, weights, i, j)
							}
							cells++
						}
					}
					cases++
				}
			}
		}
	}
	t.Log("shapes", cases, "logical cells", cells)
}
