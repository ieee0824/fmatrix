package main

import (
	"math/rand/v2"
	"testing"
)

// Construct both linear forms by hand. Correct arbitrary legal lower
// digits including negative carries, extra direct queries and tails.
func TestCheckRowPeeling(t *testing.T) {
	rng := rand.New(rand.NewPCG(578, 18))
	for _, spec := range [][3]int{{3, 5, 511}, {4, 4, 747}, {6, 3, 1000}, {6, 2, 1399}} {
		m, count, k := spec[0], spec[1], spec[2]
		for h := 1; h <= count; h++ {
			r := &rowData{m: 3 * h, k: k, n: 1, a: make([]int8, 3*h*k)}
			r.b[0] = make([]int8, k)
			for i := range r.b[0] {
				r.b[0][i] = 1
			}
			p := checkRows{height: h, n: 1, mod: m, per: count, weight: make([]int, 3*h), base: make([]int, h)}
			var queries, repairs int
			for trial := 0; trial < 128; trial++ {
				clear(r.a)
				want, got := make([]float32, 3*h), make([]float32, 3*h)
				delta, scale := 0, 1
				for i := range h {
					b := 65 + 2*rng.IntN(96)
					if m%3 == 0 && b%3 == 0 {
						b -= 2
					}
					p.base[i] = b
					cap := min(k, m*b-b/2-5)
					x, y := rng.IntN(2*cap+1)-cap, rng.IntN(2*cap+1)-cap
					if trial < 4 {
						x = cap * (1 - 2*(trial&1))
						y = cap * (1 - 2*(trial>>1))
					}
					for d, v := range [2]int{x, y} {
						row := i + d*h
						p.weight[row] = oddAbs(v)
						for j := 0; j < oddAbs(v); j++ {
							r.a[row*k+j] = int8(oddSign(v))
						}
					}
					high := rng.IntN(125) - 62
					want[i], want[h+i], want[2*h+i] = float32(x), float32(y), float32(high)
					a := centeredOdd(x, b)
					c := (x - a) / b
					u := centeredOdd(y+c, b)
					got[i], got[h+i], got[2*h+i] = float32(a), float32(u), float32(high+(y+c-u)/b)
					delta += scale * ((x - a) + m*(y-u))
					scale *= m * m
				}
				var stats checkStats
				if delta != 0 {
					p.peel(r, got, 0, 0, h, 0, delta, &stats)
				}
				queries += stats.dots
				repairs += stats.changed
				for i := range got {
					if got[i] != want[i] {
						t.Fatal(spec, h, trial, i, delta, got, want)
					}
				}
			}
			if queries == 0 || repairs == 0 {
				t.Fatal(spec, h, queries, repairs)
			}
		}
	}
}

func TestCheckRowUniqueness(t *testing.T) {
	for _, m := range []int{3, 4, 6} {
		for b := 65; b <= 255; b += 2 {
			if m%3 == 0 && b%3 == 0 {
				continue
			}
			if b*b%m != 1 {
				t.Fatal(m, b)
			}
			for v := -b/2 - 4; v <= b/2+4; v++ {
				w := m*b - oddAbs(v) - 1
				// No nonzero multiple of b in [-w-v,w-v] is divisible
				// by m. One more unit of support permits a collision.
				for q := -m; q <= m; q++ {
					x := v + q*b
					if oddAbs(x) <= w && (x-v)%m == 0 && x != v {
						t.Fatal(m, b, w, v, x)
					}
				}
				x := v - oddSign(v)*m*b
				if oddAbs(x) != w+1 || (x-v)%m != 0 {
					t.Fatal(m, b, w, v, x)
				}
			}
		}
	}
}

func TestEnergyRadixMaximal(t *testing.T) {
	for _, x := range []int{0, 1, 512, 1024, 2047} {
		for _, y := range []int{0, 1, 512, 1024, 2047} {
			for z := 0; z <= 2047; z++ {
				b := energyBase(x, y, z)
				ok := func(b int) bool { return x+b*y+b*b*z <= (1<<24)-512 }
				if b < 65 || b > 255 || b%2 == 0 || !ok(b) || b < 255 && ok(b+2) {
					t.Fatal(x, y, z, b)
				}
			}
		}
	}
}
