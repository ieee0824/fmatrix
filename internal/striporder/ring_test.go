package striporder

import (
	"math/bits"
	"math/rand"
	"testing"
)

// Independently enumerate the actual sweep and record every parent
// address. The exact maximum age justifies erasing that slot only after
// all reads. Enumerate all 524288 parent edges for n=16.
func TestCubeBandwidth(t *testing.T) {
	for n := 1; n <= 16; n++ {
		stamp := make([]int, 1<<n)
		clock, edges, worst := 0, 0, 0
		for k := 0; k <= n; k++ {
			for mask := len(stamp) - 1; mask >= 0; mask-- {
				if bits.OnesCount(uint(mask)) != k {
					continue
				}
				stamp[mask] = clock
				for b := mask; b != 0; b &= b - 1 {
					parent := mask ^ (b & -b)
					worst = max(worst, clock-stamp[parent])
					edges++
				}
				clock++
			}
		}
		if clock != len(stamp) || edges != n*(1<<(n-1)) || worst != ringSize(n) {
			t.Fatal(n, clock, edges, worst, ringSize(n))
		}
	}
	if ringSize(16) != 13495 {
		t.Fatal(ringSize(16))
	}
}

func TestRingEndpoint(t *testing.T) {
	var work [32768]byte
	var small [13497]byte
	rng := rand.New(rand.NewSource(101003))
	for n := 1; n <= 16; n++ {
		for trial := range 18 {
			q := make([]int, n)
			for j := range q {
				q[j] = 1 + rng.Intn(256)
			}
			step := 2 + rng.Intn(255)
			if trial < 4 {
				step = []int{2, 127, 255, 256}[trial]
			}
			w := ringSize(n)
			small[0], small[w+1] = 17, 127
			a, b := endpoint(q, step, work[:])
			x, y := ringEndpoint(q, step, small[1:1+w])
			if a != x || b != y || small[0] != 17 || small[w+1] != 127 {
				t.Fatal(n, trial, step, q, a, b, x, y)
			}
		}
	}
}

func TestRingPlans(t *testing.T) {
	rng := rand.New(rand.NewSource(48123))
	for n := 1; n <= 16; n++ {
		q := make([]int, n)
		for i := range q {
			q[i] = 1 + rng.Intn(256)
		}
		a, b, c, ok := Solve(q)
		x, y, z, done := SolveRing(q)
		if !ok || !done || a != x || b != y || c != z {
			t.Fatal(q, a, b, c, x, y, z)
		}
	}
}
