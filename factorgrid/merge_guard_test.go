package factorgrid

import (
	"math/rand/v2"
	"testing"
)

type guardKey struct {
	i, j int
	a, b int64
}

type guardRows struct{ left, right, both map[[9]int64]bool }

// Count all crossing types and the excess of their left, right and
// joint restrictions directly. For a one-sided excess with u distinct
// patterns there must be exactly u-1 live guards on that side.
func directGuards(a []int64, d, l, k, h int) (base, left, right, both int) {
	groups := map[guardKey]*guardRows{}
	for b := 0; b < len(a); b += d {
		row := a[b : b+d]
		i, j := k-1, k
		for i >= l && row[i] == 0 {
			i--
		}
		for j < h && row[j] == 0 {
			j++
		}
		if i < l || j >= h {
			continue
		}
		key := guardKey{i, j, row[i], row[j]}
		g := groups[key]
		if g == nil {
			g = &guardRows{map[[9]int64]bool{}, map[[9]int64]bool{}, map[[9]int64]bool{}}
			groups[key] = g
		}
		var x, y, z [9]int64
		copy(x[:], row[l:k])
		copy(y[:], row[k:h])
		copy(z[:], row[l:h])
		g.left[x] = true
		g.right[y] = true
		g.both[z] = true
	}
	for _, g := range groups {
		base++
		left += len(g.left) - 1
		right += len(g.right) - 1
		both += len(g.both) - 1
	}
	return
}
func TestMergeGuardHistories(t *testing.T) {
	rng := rand.New(rand.NewPCG(97, 443))
	total := 0
	for trial := range 600 {
		d, r := 1+rng.IntN(9), 1+rng.IntN(21)
		a := make([]int64, d*r)
		var e []mergeEntry
		want := map[guardKey]bool{}
		for i := range r {
			prev := -1
			for j := range d {
				v := []int64{0, 0, 0, 0, 1, 1, 1, 1, -1 << 63, 1<<63 - 1, -5, 4}[(rng.IntN(8)+trial%5)%12]
				if i%5 == 4 {
					v = a[(i-1)*d+j]
				}
				if v == 0 {
					continue
				}
				a[i*d+j] = v
				if prev >= 0 {
					want[guardKey{prev, j, a[i*d+prev], v}] = true
				}
				e = append(e, mergeEntry{j, i, v})
				prev = j
			}
		}
		rng.Shuffle(len(e), func(i, j int) { e[i], e[j] = e[j], e[i] })
		count, g := mergeGuards(d, r, e)
		if count != len(want) || len(g) > 2*len(e) {
			t.Fatal(trial, count, len(want), len(g))
		}
		for l := 0; l < d; l++ {
			for k := l + 1; k < d; k++ {
				for h := k + 1; h <= d; h++ {
					x, y := 0, 0
					for _, v := range g {
						if l < v.first && v.last < h && v.lo <= k && k <= v.hi {
							if v.first < v.lo {
								x++
							} else {
								y++
							}
						}
					}
					_, xl, yl, z := directGuards(a, d, l, k, h)
					if x != xl || y != yl || max(x, y) > z || (x+y == 0) != (z == 0) {
						t.Fatal(trial, d, r, a, l, k, h, x, y, xl, yl, z, g)
					}
					total++
				}
			}
		}
	}
	t.Log("all split positions", total)
}
