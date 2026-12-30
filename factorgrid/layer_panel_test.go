package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTwoWeights(t *testing.T) {
	// Independent Pascal rows, including central and unequal layers,
	// and shapes that are too big to materialize.
	const bound = int(^uint(0) >> 1)
	var c [128]int
	c[0] = 1
	count := 0
	for k := 1; k <= 120; k++ {
		for j := k; j > 0; j-- {
			if c[j] > bound-c[j-1] {
				c[j] = bound
			} else {
				c[j] += c[j-1]
			}
		}
		for r := 1; r <= k/2; r++ {
			for s := r; s <= k/2; s++ {
				if c[s] > bound/c[r] {
					break
				}
				a, b, d, ok := twoWeights(c[r], c[s], r+1)
				if !ok || a != k || b != r || d != s {
					t.Fatal(k, r, s, a, b, d)
				}
				count++
			}
		}
	}
	for _, bad := range [][3]int{{0, 0, 0}, {2, 3, 1}, {3, 2, 2}, {3, 4, 2}, {6, 11, 3}, {10, 11, 3}, {6, 6, 4}, {math.MaxInt, math.MaxInt, 2}, {2, math.MaxInt, 2}, {1, 1, 1}, {3, 3, math.MaxInt}} {
		if _, _, _, ok := twoWeights(bad[0], bad[1], bad[2]); ok {
			t.Fatal(bad)
		}
	}
	t.Log("admissible shapes", count)
}

func TestLayerClasses(t *testing.T) {
	// Distinct ratios beyond the linked-list budget and a final
	// repeated value. Aliasing next with ids breaks the radix fallback.
	a := make([]int64, 36)
	for i := range 18 {
		a[i] = 1
		a[i+18] = int64(i + 1)
	}
	a[35] = 2
	v, _ := source(a, 2, 18)
	c := classifyLayer(v)
	if len(c.rep) != 17 || c.ids[1] != c.ids[17] || c.rep[c.ids[1]] != 17 {
		t.Fatal(c)
	}
	// The smaller scale occurs only on a discarded copy.
	v, _ = source([]int64{1, 2, 2, 4, 4, 2}, 3, 2)
	p, ok := inspectLayers(v)
	if !ok || !slices.Equal(p.rowscale, []uint64{1, 2, 2}) || !slices.Equal(p.colscale, []uint64{1, 1}) {
		t.Fatal(p)
	}
}

func crossFixture(rng *rand.Rand, k, r, s int, w []uint64, x, y int) ([]int64, []int, []int) {
	side := func(t, copies int) []int {
		a := layerMasks(k, t)
		for range copies {
			a = append(a, a[rng.IntN(len(a))])
		}
		rng.Shuffle(len(a), func(i, j int) { a[i], a[j] = a[j], a[i] })
		return a
	}
	a, b := side(r, x), side(s, y)
	vals := make([]int64, len(a)*len(b))
	for i, u := range a {
		for j, v := range b {
			d := min(r, s) - bits.OnesCount(uint(u&v))
			vals[i*len(b)+j] = int64(w[d]) * int64(i%5+1) * int64(j%7+1)
			if (i/3+j)%2 != 0 {
				vals[i*len(b)+j] *= -1
			}
		}
	}
	return vals, a, b
}

func TestInspectLayers(t *testing.T) {
	rng := rand.New(rand.NewPCG(262, 612))
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				w := []uint64{13, 3, 19, 5, 12, 2}[:min(r, s)+1]
				a, x, y := crossFixture(rng, k, r, s, w, 56, 3)
				v, _ := source(a, len(x), len(y))
				p, ok := inspectLayers(v)
				if !ok || p.flipped != (r > s) || p.small.k != k || p.small.r != min(r, s) || p.large.r != max(r, s) || len(p.palette) != len(w) {
					t.Fatal(k, r, s, p)
				}
				if p.flipped {
					x, y = y, x
				}
				for i, u := range x {
					for j, b := range y {
						d := min(r, s) - bits.OnesCount(uint(u&b))
						if p.cell(i, j) != w[d] || p.value(p.left.ids[i], p.right.ids[j]) != w[d] {
							t.Fatal(k, r, s, i, j)
						}
					}
				}
			}
		}
	}
}
