package factorgrid

import (
	"math/rand/v2"
	"testing"
)

// Give arbitrary costs to each cut and pair of truncated child
// lengths. There need be no underlying matrix or monotonicity.
// Compare to the full cubic recurrence and reprice the reconstructed tree.
func TestMergeBandPaths(t *testing.T) {
	rng := rand.New(rand.NewPCG(66351, 931394))
	trials := 0
	for d := 2; d <= 32; d++ {
		for b := 2; b <= d; b++ {
			local := newBandLocal(d, b)
			price := func(l, k, h int) (int, int) {
				x, y := min(k-l, b), min(h-k, b)
				seed := uint64((k*b+x)*b + y)
				low := int((seed * 0x94d049bb133111eb) >> 60)
				high := low
				if x == b || y == b {
					high += int((seed * 0xbf58476d1ce4e5b9) >> 59)
				}
				return low, high
			}
			for h := 2; h <= d; h++ {
				for l := h - 2; l >= max(0, h-2*b+2); l-- {
					for k := min(h-1, l+b-1); k >= max(h-b+1, l+1); k-- {
						v, _ := price(l, k, h)
						local.put(l, k, h, v)
					}
				}
			}
			for _, w := range []bandWeights{{1, 0}, {0, 1}, {1, 1}, {int64(rng.IntN(5)), int64(rng.IntN(5))}} {
				trials++
				value, order := local.best(w, price)
				charge := func(l, k, h int) int64 {
					x, y := price(l, k, h)
					return int64(x)*w.low + int64(y)*w.high
				}
				v := make([]int64, d*d)
				get := func(l, h int) int64 { return v[l*d+h-1] }
				for h := 2; h <= d; h++ {
					for l := h - 2; l >= 0; l-- {
						var cost int64 = 1 << 60
						for k := l + 1; k < h; k++ {
							cost = min(cost, get(l, k)+get(k, h)+charge(l, k, h))
						}
						v[l*d+h-1] = cost
					}
				}
				seen := make([]bool, d-1)
				for _, k := range order[1:] {
					if k > 0 || k < 2-d || seen[-k] {
						t.Fatal(d, b, order)
					}
					seen[-k] = true
				}
				var check func(int, int) int64
				check = func(l, h int) int64 {
					if h-l == 1 {
						return 0
					}
					k := l + 1
					for i := k + 1; i < h; i++ {
						if order[i] > order[k] {
							k = i
						}
					}
					return check(l, k) + check(k, h) + charge(l, k, h)
				}
				if value != get(0, d) || value != check(0, d) {
					t.Fatal(d, b, w, value, get(0, d), check(0, d), order)
				}
			}
		}
	}
	t.Log("two-state paths and full interval optima", trials)
}
