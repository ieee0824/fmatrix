package main

import (
	"math/rand/v2"
	"testing"
)

func TestSafeMargin(t *testing.T) {
	rng := rand.New(rand.NewPCG(71234, 2187))
	for trial := 0; trial < 4096; trial++ {
		weights := [3]int{rng.IntN(520), rng.IntN(520), rng.IntN(620)}
		if trial == 0 {
			weights = [3]int{0, 0, 0}
		}
		q, v, s := safeMargin(weights)
		best := -1
		for a := 0; a <= max(weights[0], weights[1], weights[2]); a++ {
			x, y, z := min(a, weights[0]), min(a, weights[1]), min(a, weights[2])
			b, c := 129, 129
			for b <= weights[0]+x || b < 2*x+5 {
				b += 2
			}
			for c <= weights[1]+y || c < 2*y+3 {
				c += 2
			}
			if b > 511 || c > 511 {
				continue
			}
			total := weights[0] + b*weights[1] + b*c*weights[2]
			limit := x + b*y + b*c*z
			if limit > (1<<24)-512 || total+limit > 1<<25 {
				continue
			}
			best = a
			if a == s && (q.low != b || q.middle != c || v.raw < limit || v.low < x || v.mid < y) {
				t.Fatal(weights, a, q, v)
			}
		}
		if best != s {
			t.Fatal(weights, best, s)
		}
	}
}

func TestMarginOrder(t *testing.T) {
	for n := 3; n <= 513; n += 3 {
		w := make([]int, n)
		for i := range w {
			w[i] = (37*i + 11*i*i) % 31
		}
		for _, balanced := range []bool{false, true} {
			seen := make([]bool, n)
			order := marginOrder(w, balanced)
			for i, g := range order {
				for j, r := range g {
					if seen[r] || !balanced && r != i+j*(n/3) {
						t.Fatal(n, i, r)
					}
					seen[r] = true
				}
				if balanced {
					if w[g[0]] > w[g[1]] || w[g[1]] > w[g[2]] {
						t.Fatal("thirds", g)
					}
					if i > 0 {
						o := order[i-1]
						if w[o[0]]+w[o[2]] > w[g[0]]+w[g[2]] || w[o[1]] < w[g[1]] {
							t.Fatal("order", i)
						}
					}
				}
			}
			for _, v := range seen {
				if !v {
					t.Fatal("unvisited row")
				}
			}
		}
	}
}
