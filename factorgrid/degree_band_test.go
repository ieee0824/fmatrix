package factorgrid

import (
	"math"
	"math/bits"
	"testing"
)

// Count the retained additions of the bit-by-bit zeta transform
// rather than using any of the streaming schedule's closed forms.
func bitBandCost(k, a, lo, hi int) int {
	cost := 0
	for axis := 0; axis < k; axis++ {
		for mask := 0; mask < 1<<k; mask++ {
			if mask&(1<<axis) != 0 {
				continue
			}
			fixed := bits.OnesCount(uint(mask) & ((1 << axis) - 1))
			tail := bits.OnesCount(uint(mask) >> (axis + 1))
			// A prefix with fixed ones has a possible input of weight a
			// on each side of the axis. Descendants can finish the output
			// at a degree between fixed and fixed+tail.
			if fixed+tail < a && a <= axis+tail && fixed <= hi && fixed+tail >= lo {
				cost++
			}
		}
	}
	return cost
}

func TestDegreeBandCounts(t *testing.T) {
	cases := 0
	for k := 2; k <= 13; k++ {
		for a := 1; a <= k/2; a++ {
			for hi := 0; hi <= a; hi++ {
				for lo := 0; lo <= hi; lo++ {
					b, ok := planBand(k, a, lo, hi)
					values := 0
					for j := lo; j <= hi; j++ {
						values += len(layerMasks(k, j))
					}
					extra := 0
					for d := 2; d <= a-hi; d++ {
						if hi > 0 {
							extra += len(layerMasks(k-d, hi-1))
						}
					}
					adds := bitBandCost(k, a, lo, hi)
					if !ok || b.values != values || b.spare != extra || b.downAdds != adds || b.upAdds != adds+values-len(layerMasks(k, a)) {
						t.Fatal(k, a, lo, hi, b, values, extra, adds)
					}
					cases++
				}
			}
		}
	}
	b, ok := planBand(16, 8, 0, 2)
	if !ok || b.order != 12870 || b.values != 137 || b.spare != 60 || b.control != 33 || b.downAdds != 69343 || b.upAdds != 56610 {
		t.Fatal(b)
	}
	t.Log("bands", cases)
}

func TestDegreeBandBounds(t *testing.T) {
	for _, z := range [][4]int{{2, 0, 0, 0}, {2, 1, 0, 2}, {4, 2, 2, 1}, {5, 2, -1, 0}, {3, 2, 0, 1}, {math.MaxInt, 1, 0, 1}, {math.MaxInt / 8, 2, 0, 2}, {200, 31, 0, 1}, {300, 34, 0, 1}} {
		if _, ok := planBand(z[0], z[1], z[2], z[3]); ok {
			t.Fatal(z)
		}
	}
	if _, ok := planBand(130, 1, 0, 1); !ok {
		t.Fatal("singletons")
	}
	if _, ok := planBand(130, 2, 2, 2); !ok {
		t.Fatal("edges")
	}
}
