package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSpacingExamples(t *testing.T) {
	rng := rand.New(rand.NewPCG(601, 3))
	samples := 0
	for _, p := range spacingExamples() {
		p.verify()
		c, weights := p.coeff()
		var price, square int64
		for _, a := range c {
			price += a
			square += a * a
		}
		if p0, q0 := p.prices(); p0 != price || q0 != square {
			t.Fatal(p, p0, q0, price, square)
		}
		h := make([]int, len(c))
		for trial := range 500 {
			var y int64
			for j, z := range weights {
				h[j] = rng.IntN(p.m)
				if trial < p.m {
					h[j] = trial
				}
				y += int64(h[j]) * z
			}
			got := p.decode(y)
			if !slices.Equal(got, h) {
				t.Fatal(p, h, got)
			}
			samples++
		}
	}
	t.Log("examples", len(spacingExamples()), "recoveries", samples)
}

// Independently try all five weights from all three positions for m=4.
// Under either target budget each weight is at most 12. Repetitions
// within a position have an immediate collision. Negating a weight
// or permuting the five digits does not affect injectivity or cost.
func TestSpacingExhaustive(t *testing.T) {
	for b := 7; b <= 16; b++ {
		var weights [5]int
		seen := make([]int, 1+3*12*5*b*b)
		trials, good := 0, 0
		var unique func(int, int) bool
		unique = func(i, x int) bool {
			if i == len(weights) {
				if seen[x] == trials {
					return false
				}
				seen[x] = trials
				return true
			}
			for a := range 4 {
				if !unique(i+1, x+a*weights[i]) {
					return false
				}
			}
			return true
		}
		bestP, bestV := 100, 100
		var search func(int, int, int, int)
		search = func(start, i, p, q int) {
			if i == 5 {
				trials++
				if unique(0, 0) {
					good++
					bestP = min(bestP, p)
					bestV = min(bestV, q)
				}
				return
			}
			for j := start; j < 36; j++ {
				c := j%12 + 1
				if p+c+4-i > 12 && q+c*c+4-i > 38 {
					continue
				}
				weights[i] = c * [3]int{1, b, b * b}[j/12]
				search(j+1, i+1, p+c, q+c*c)
			}
		}
		search(0, 0, 0, 0)
		if trials != 606 {
			t.Fatal(b, trials)
		}
		if b >= 8 && b <= 15 && (bestP != 12 || bestV != 38 || good != 1) {
			t.Fatal(b, bestP, bestV, good)
		}
		if b == 7 && good != 0 || b == 16 && (bestP != 11 || bestV != 35 || good != 8) {
			t.Fatal(b, bestP, bestV, good)
		}
		t.Log("b", b, "layouts", trials, "injective", good)
	}
}
