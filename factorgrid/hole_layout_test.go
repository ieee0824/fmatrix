package factorgrid

import (
	"math"
	"math/bits"
	"testing"
)

// Enumerate every local butterfly. The two bit choices feed an
// addition only when both sides are live and the result is needed.
// Count the adjoint by testing its fan-in directly.
func holeOracle(k, a int, degrees uint64) (down, up int) {
	for j := 0; j < k; j++ {
		for m := 0; m < 1<<k; m++ {
			if m&(1<<j) != 0 {
				continue
			}
			p, h := bits.OnesCount(uint(m)&((1<<j)-1)), bits.OnesCount(uint(m)>>(j+1))
			zero := p <= a-h && a-h <= j
			one := p <= a-h-1 && a-h-1 <= j
			reachable := degrees >> p
			span := (uint64(1) << (h + 1)) - 1
			low, high := reachable&span != 0, (reachable>>1)&span != 0
			if low && zero && one {
				down++
			}
			if one && low && high {
				up++
			}
		}
	}
	return
}
func TestHolePrices(t *testing.T) {
	count := 0
	for k := 2; k <= 13; k++ {
		for a := 1; a <= k/2; a++ {
			for d := uint64(1); d < uint64(2)<<a; d++ {
				down, up := holeOracle(k, a, d)
				p, ok := planHoleLayout(k, a, d, false)
				q, valid := planHoleLayout(k, a, d, true)
				if !ok || !valid || p.downAdds != down || p.upAdds != up || q.downAdds != down || q.upAdds != up {
					t.Fatal(k, a, d, p, q, down, up)
				}
				total, spare, extra := 0, 0, 0
				for i := 0; i <= a; i++ {
					if d>>i&1 == 0 {
						continue
					}
					total += len(layerMasks(k, i))
					if i == a {
						continue
					}
					j := i + 1
					for j < a && d>>j&1 == 0 {
						j++
					}
					if i > 0 {
						for u := 2; u <= j-i; u++ {
							spare += len(layerMasks(k-u, i-1))
						}
					}
					if j < a {
						extra += len(layerMasks(k-(j-i), i))
					}
				}
				if p.values != total || q.values != total || p.spare != spare || q.spare != spare+extra || q.spare >= total {
					t.Fatal(k, a, d, p, q, total, spare, extra)
				}
				count++
			}
		}
	}
	t.Log("degree sets", count)
}

func TestHoleLimits(t *testing.T) {
	for _, b := range [][3]int{{-1, 1, 1}, {3, 0, 1}, {6, 4, 3}, {8, 3, 0}, {8, 3, 16}, {8, 3, 17}, {math.MaxInt, 1, 1}, {200, 31, 3}, {600, 33, 1}} {
		if _, ok := planHoleLayout(b[0], b[1], uint64(b[2]), false); ok {
			t.Fatal(b)
		}
	}
	a, ok := planHoleLayout(18, 8, 1|1<<3|1<<7, false)
	if !ok || a.values != 32641 || a.spare != 316 || a.downAdds+a.upAdds != 965389 {
		t.Fatal(a)
	}
	b, ok := planHoleLayout(16, 8, 1|1<<6, false)
	if !ok || b.values+b.spare != 10011 {
		t.Fatal(b)
	}
}
