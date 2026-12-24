package cyclic

import (
	"math"
	"testing"
)

func TestSharedStride(t *testing.T) {
	total, multiple := 0, 0
	for m := uint32(2); m <= 260; m++ {
		for a := uint32(1); a < m; a++ {
			if gcd(a, m) != 1 {
				continue
			}
			for _, w := range [][2]int{{1, 1}, {1, 2}, {3, 2}, {11, 29}, {211, 3}, {7, 91}, {math.MaxInt32, math.MaxInt32 - 1}} {
				x, y := w[0], w[1]
				got := sharedStride(m, a, x, y)
				best := stride{cost: math.MaxUint64}
				for c := uint32(1); c < m; c++ {
					e := a * c % m
					r := min(e, m-e)
					n := uint64(c)*uint64(x) + uint64(r)*uint64(y)
					if n < best.cost {
						best = stride{c, r, r != e, n}
					}
				}
				if got != best {
					t.Fatal(m, a, w, got, best)
				}
				if gcd(got.left, m) > 1 {
					multiple++
				}
				total++
			}
		}
	}
	if multiple == 0 {
		t.Fatal("no split cycles")
	}
	t.Log(total, multiple)
}

// Blocks near the upper bound stress every 32-bit product in the
// continued-fraction recurrence and both signs of the right step.
func TestLargeStride(t *testing.T) {
	const m = math.MaxInt32
	for _, a := range []uint32{1, 2, 3, m / 3, m / 2, m/2 + 1, m - 1, 1134903170} {
		for _, weights := range [][2]int{{1, m}, {m, 1}, {m, m}} {
			x, y := weights[0], weights[1]
			z := sharedStride(m, a, x, y)
			e := uint32((uint64(a) * uint64(z.left)) % m)
			if z.backward {
				e = m - e
			}
			if e != z.right || z.left == 0 || z.right == 0 || z.cost != uint64(x)*uint64(z.left)+uint64(y)*uint64(z.right) {
				t.Fatal(a, x, y, z)
			}
			if x == m && y == 1 && z.left != 1 || x == 1 && y == m && z.right != 1 {
				t.Fatal(a, x, y, z)
			}
		}
	}
}
