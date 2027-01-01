package main

import (
	"math/rand/v2"
	"testing"
)

func TestPowersDigits(t *testing.T) {
	rng := rand.New(rand.NewPCG(62340, 21935))
	edges := [...]int{-511, -510, -17, -16, -1, 0, 1, 16, 17, 510, 511}
	n := len(edges)
	count := n * n * n * n * n
	for j := range count + 100000 {
		var x [5]int
		u := j
		for i := range x {
			if j < count {
				x[i] = edges[u%n]
				u /= n
			} else {
				x[i] = rng.IntN(1023) - 511
			}
		}
		a, b := encodePowers(x)
		if max(a, -a, b, -b) > 16761311 {
			t.Fatal(x, a, b)
		}
		if got := decodePowers(a, b); got != x {
			t.Fatal(x, a, b, got)
		}
	}
	// True low bit would disappear if we formed r-32*s in float32.
	a, b := encodePowers([5]int{1, 0, 0, 17, 0})
	if int(float32(a)-float32(32*b)) == a-32*b {
		t.Fatal("missing rounding witness")
	}
	for _, scaled := range []bool{false, true} {
		tab := powersTable(scaled)
		for i := range 243 {
			p := tab.values[i]
			if scaled {
				p[0] *= scaledBack
				p[1] *= scaledBack
			}
			x := decodePowers(int(p[0]), int(p[1]))
			for j, v := range x {
				if float32(v) != tritTable[i][j] {
					t.Fatal(i, scaled, j, v)
				}
			}
		}
	}
}

func TestPowersThreshold(t *testing.T) {
	for _, k := range []int{5, 511, 512, 515, 640, 641} {
		a := make([]int8, k*4)
		dst := make([]float32, len(a))
		for i := range a {
			if i%k < 511 {
				a[i] = int8(1 - 2*(i%2))
			}
		}
		for _, bump := range []bool{false, true} {
			if bump {
				a[len(a)-1] = 1
			}
			if readPowersLeft(dst, storePlain(a), k) != (k <= 511 || !bump) {
				t.Fatal(k, bump)
			}
			for i, v := range dst {
				if v != float32(a[i]) {
					t.Fatal(k, i, v)
				}
			}
		}
	}
}
