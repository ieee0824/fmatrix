package main

import (
	"math/bits"
	"testing"
)

func TestAnchoredExhaustive(t *testing.T) {
	for r := 1; r <= 5; r++ {
		for mask := 0; mask < 1<<(3*r); mask++ {
			w := make([]int, 3*r)
			for i := range w {
				w[i] = mask >> i & 1
			}
			groups, ok := anchoredRows(w, 0)
			if ok != (bits.OnesCount(uint(mask)) <= r) {
				t.Fatal("capacity", r, mask)
			}
			if !ok {
				continue
			}
			seen, changes, p, s := 0, 0, 0, 0
			for i, g := range groups {
				p += w[i] + w[r+i]
				s += max(0, w[i]+w[r+i]+w[2*r+i]-1)
				for d, u := range g {
					if u < 0 || u >= 3*r || seen&(1<<u) != 0 {
						t.Fatal("row partition", r, mask, g)
					}
					seen |= 1 << u
					if d < 2 && w[u] != 0 {
						t.Fatal("overflow", r, mask, g)
					}
					if u >= 2*r && u != 2*r+i {
						t.Fatal("input alias", r, mask, g)
					}
					if u != d*r+i {
						changes++
					}
				}
			}
			if changes != 2*p+s {
				t.Fatal("nonminimal", r, mask, changes, p, s)
			}
		}
	}
}
