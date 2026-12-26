package main

import (
	"math/bits"
	"slices"
	"testing"
)

func coreSize(g []int) int {
	deg := slices.Clone(g)
	left := len(g)
	for {
		changed := false
		for i, v := range deg {
			if bits.OnesCount(uint(v)) != 1 {
				continue
			}
			j := bits.TrailingZeros(uint(v))
			deg[j] &^= 1 << i
			deg[i] = 0
			left--
			changed = true
		}
		if !changed {
			return left
		}
	}
}

func TestFixedFirst(t *testing.T) {
	// For each threshold, induction can only be used after checking
	// smaller counts in that family. Compare the first success.
	for extent := 3; extent <= 7; extent++ {
		for slack := 1; slack <= 3; slack++ {
			for r := 4; r <= 7; r++ {
				makeCase := func() problem { return problem{target: key{r, 2 * r}, threshold: 2*r - slack} }
				x, y := makeCase(), makeCase()
				_, a := x.limited(extent, 0)
				_, b := y.limited(extent, 4)
				if (a < 0) != (b < 0) {
					t.Fatal(extent, slack, r, a, b)
				}
				if a >= 0 {
					break
				}
			}
		}
	}
}
