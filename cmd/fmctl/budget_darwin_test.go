package main

import (
	"math/rand/v2"
	"testing"
)

func TestFitGridAgainstExhaustive(t *testing.T) {
	rng := rand.New(rand.NewPCG(160, 231))
	for trial := 0; trial < 2500; trial++ {
		m, k, n := 1+rng.IntN(53), 1+rng.IntN(79), 1+rng.IntN(47)
		hmax, wmax := 1+rng.IntN(m), 1+rng.IntN(n)
		budget := 24 + rng.IntN(4*(k*(m+n)+m*n))
		var best int64
		var peak int
		for y := 1; y <= hmax; y++ {
			for x := 1; x <= wmax; x++ {
				used := 24 + 4*(k*(y+x)+x*y)
				if used > budget {
					continue
				}
				// Sum all requests independently, including short edge tiles.
				var cost int64
				for i := 0; i < m; i += y {
					for j := 0; j < n; j += x {
						cost += int64(24 + 4*k*(min(m-i, y)+min(n-j, x)))
					}
				}
				if best == 0 || cost < best || cost == best && used < peak {
					best, peak = cost, used
				}
			}
		}
		h, w, err := fitGrid(m, k, n, hmax, wmax, budget)
		if best == 0 && err != nil {
			continue
		}
		if err != nil || h < 1 || w < 1 || h > hmax || w > wmax || gridCost(m, k, n, h, w) != best ||
			24+4*(k*(h+w)+h*w) != peak {
			t.Fatalf("case %d: %dx%dx%d limits=%dx%d budget=%d got %dx%d %v, want cost=%d peak=%d",
				trial, m, k, n, hmax, wmax, budget, h, w, err, best, peak)
		}
	}
}

func TestBudgetLimits(t *testing.T) {
	old := *tileMiB
	defer func() { *tileMiB = old }()
	for _, invalid := range []int{-1, 194} {
		*tileMiB = invalid
		if _, _, err := tileShape(10, 10, 10, 0, 0); err == nil {
			t.Fatal(invalid)
		}
	}
	for _, dims := range [][3]int{{8192, 8192, 8192}, {8192, 1, 8192}, {1, 8192, 8192}, {8192, 8192, 1}, {5678, 2345, 5678}} {
		m, k, n := dims[0], dims[1], dims[2]
		var prev int64
		for limit := 1; limit <= 193; limit++ {
			*tileMiB = limit
			h, w, err := tileShape(m, k, n, 0, 0)
			used := 4*k*(h+w) + 24
			if err != nil || min(h, w) < 1 || h > m || w > n || used+4*h*w > limit<<20 ||
				used > 129<<20 || h*k*w > 1<<36 || h*w > 1<<24 {
				t.Fatal(dims, limit, h, w, err)
			}
			cost := gridCost(m, k, n, h, w)
			if prev > 0 && cost > prev {
				t.Fatal("more memory increased traffic", cost, prev)
			}
			prev = cost
		}
	}
	*tileMiB = 145
	if h, w, err := tileShape(8192, 8192, 8192, 0, 0); err != nil || h != 2048 || w != 2048 ||
		gridCost(8192, 8192, 8192, h, w) != 1<<31+16*24 {
		t.Fatal(h, w, err)
	}
}
