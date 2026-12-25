//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkGuardGrid(t *testing.T, a latticeCase, limit int) ([]int, int64) {
	t.Helper()
	price := ShareGuarded.price()
	ends, cost := shareLattice(a.ptr, a.ids, a.groups, limit, price)
	want, exact := sharePlan(a.ptr, a.ids, a.groups, limit, price)
	if cost != exact || !slices.Equal(ends, want) {
		t.Fatal("guard grid", len(a.ptr)-1, a.groups, limit, ends, cost, want, exact)
	}
	return ends, cost
}

func TestGuardGridInterior(t *testing.T) {
	for f := 8; f <= 10; f++ {
		for _, l := range []int{4, 5, 9, 20, 127, 255, 256} {
			k := l + 2
			a := latticeCase{ptr: make([]int, k+1), groups: f}
			for j := range k {
				for i := range f {
					a.ids = append(a.ids, i)
				}
				a.ptr[j+1] = len(a.ids)
			}
			ends, cost := checkGuardGrid(t, a, l)
			if !slices.Equal(ends, []int{3, k}) || cost != int64(13*k+2*(45+17*f)) {
				t.Fatal("lost exceptional three", f, l, ends, cost)
			}
			if l == 256 {
				var g cutLatticeGrid
				g.prepareGuard(a.ptr, a.ids, l)
				if g.n != 6 || g.last != 8 || !slices.Equal(g.offsets[:7], []uint16{0, 1, 2, 3, 4, 255, 256}) {
					t.Fatal("expected eight candidate intervals", g.n, g.last, g.offsets[:7])
				}
			}
		}
	}
	a := latticeCase{ptr: make([]int, 24), groups: 9}
	for j := range 23 {
		if j < 2 || j >= 5 {
			for i := range a.groups {
				a.ids = append(a.ids, i)
			}
		}
		a.ptr[j+1] = len(a.ids)
	}
	if ends, cost := checkGuardGrid(t, a, 20); !slices.Equal(ends, []int{6, 23}) || cost != 13*180-1684 {
		t.Fatal("equal price but wrong cut", ends, cost)
	}
}

func TestGuardGridRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(901207, 5516))
	reduced := 0
	for trial := range 1024 {
		k := 2 + rng.IntN(512)
		limit := 1 + rng.IntN(min(k, 256))
		a := latticeCase{ptr: make([]int, k+1), groups: 8 + rng.IntN(20)}
		var col []int
		for j := range k {
			if j == 0 || rng.IntN(25) == 0 {
				col = col[:0]
				if trial%2 == 0 {
					for i := range 8 + rng.IntN(min(4, a.groups-7)) {
						col = append(col, i)
					}
				} else {
					for i := range a.groups {
						if rng.IntN(3) != 0 {
							col = append(col, i)
						}
					}
				}
			}
			if trial%7 == 0 && rng.IntN(2) == 0 {
				slices.Reverse(col)
			}
			a.ids = append(a.ids, col...)
			a.ptr[j+1] = len(a.ids)
		}
		checkGuardGrid(t, a, limit)
		var g cutLatticeGrid
		g.prepareGuard(a.ptr, a.ids, limit)
		if g.last < k {
			reduced++
		}
	}
	t.Log("fewer candidate intervals", reduced, "out of 1024")
	if reduced == 0 {
		t.Fatal("never exercised a reduced grid")
	}
}
