package cyclic

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Algebraically separate reference, based on the Euclidean recursion
// for floor sums. The two sums may be large even for a one-point hit.
func floors(n, m, a, b uint64) uint64 {
	var s uint64
	for {
		if a >= m {
			s += n * (n - 1) / 2 * (a / m)
			a %= m
		}
		if b >= m {
			s += n * (b / m)
			b %= m
		}
		y := a*n + b
		if y < m {
			return s
		}
		n, b, m, a = y/m, y%m, a, m
	}
}

func byFloors(n, m, a, b, t uint32) uint32 {
	l, h, u, v := uint64(n), uint64(m), uint64(a), uint64(b)
	return uint32(l + floors(l, h, u, v) - floors(l, h, u, v+h-uint64(t)))
}

func TestRectangle(t *testing.T) {
	total := 0
	for m := uint32(1); m <= 30; m++ {
		for a := range m {
			for b := range m {
				for width := range m + 1 {
					var count uint32
					for n := range m + 1 {
						got := rectangle(n, m, a, b, width)
						want := byFloors(n, m, a, b, width)
						if got != count || want != count {
							t.Fatal(n, m, a, b, width, got, count, want)
						}
						total++
						if (a*n+b)%m < width {
							count++
						}
					}
				}
			}
		}
	}
	t.Log(total)
}

func TestRectangleLong(t *testing.T) {
	rng := rand.New(rand.NewPCG(316256, 32162635))
	for i := range 200000 {
		m := uint32(math.MaxInt32)
		switch i % 3 {
		case 0:
			m = 1 + rng.Uint32N(m)
		case 1:
			m = 65537
		}
		n, a, b, w := rng.Uint32N(m+1), rng.Uint32N(m), rng.Uint32N(m), rng.Uint32N(m+1)
		got := rectangle(n, m, a, b, w)
		want := byFloors(n, m, a, b, w)
		if got != want || got > n {
			t.Fatal(n, m, a, b, w, got, want)
		}
	}
}
