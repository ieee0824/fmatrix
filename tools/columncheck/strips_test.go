package main

import (
	"math"
	"testing"
)

func TestStripBoundary(t *testing.T) {
	for _, sigma := range []float64{1, 1.25, 1.5, 3, 7} {
		for _, epsilon := range []float64{-0.01, 0, 0.01} {
			r := 4*sigma + epsilon
			v := stripRelax{r, r * sigma}
			n, c := v.minimum()
			if (n == 1) != (epsilon <= 0) || epsilon > 0 && c >= v.fixed(1) {
				t.Fatal(v, n, c)
			}
			if epsilon == 0 && math.Abs(c-v.fixed(2)) > 1e-13 {
				t.Fatal("boundary", v, c, v.fixed(2))
			}
		}
	}
}

// For a fixed number of bands, integer cuts on a uniform real grid
// enclose the relaxed optimum from above. Use an independent minimum
// over every possible previous cut on that grid.
func TestStripRelaxedAgainstGrid(t *testing.T) {
	const scale = 24
	for _, rows := range []int{2, 4, 7, 10, 19, 32, 51} {
		for _, sigma := range []float64{1, 1.5, 3} {
			v := stripRelax{float64(rows), float64(rows) * sigma}
			n := rows * scale
			prev := make([]float64, n+1)
			for i := 1; i <= n; i++ {
				prev[i] = math.Inf(1)
			}
			for bands := 1; bands <= min(7, rows); bands++ {
				next := make([]float64, n+1)
				for i := range next {
					next[i] = math.Inf(1)
					z := v.spare + float64(n-i)/scale
					for j := 0; j <= i-scale; j++ {
						x := float64(i-j) / scale
						next[i] = min(next[i], prev[j]+(x+1)/z)
					}
				}
				cost := v.fixed(bands)
				if cost > next[n]+1e-12 || next[n]-cost > 0.001 {
					t.Fatal(v, bands, cost, next[n])
				}
				prev = next
			}
		}
	}
}

func TestStripRelaxedSearch(t *testing.T) {
	for _, sigma := range []float64{1, 1.5, 3, 8} {
		for _, r := range []float64{1, 1.5, 2, 3.25, 6, 7, 13, 18.5, 33, 65.2, 128, 507, 1024} {
			v := stripRelax{r, r * sigma}
			n, c := v.minimum()
			prev, diff := v.fixed(1), math.Inf(-1)
			for i := 2; i <= min(int(r), 50); i++ {
				f := v.fixed(i)
				if f < c-1e-13 || f-prev < diff-1e-13 {
					t.Fatal(v, n, c, i, f, prev, diff)
				}
				diff, prev = f-prev, f
			}
			lb, _, _ := v.terms()
			if lb > c+1e-13 {
				t.Fatal("potential", v, n, lb, c)
			}
		}
	}
}

func TestStripRoundingTerm(t *testing.T) {
	for _, sigma := range []float64{1, 1.5, 3, 8} {
		for i := 0; i <= 64; i++ {
			r := math.Exp2(10 + float64(i)/8)
			v := stripRelax{r, r * sigma}
			n, best := v.minimum()
			j, a, last := v.terms()
			if float64(n) != math.Floor(a) && float64(n) != math.Ceil(a) {
				t.Fatal("count", v, n, a)
			}
			if math.Abs(best-last)*r*r > 2 || j > best+1e-13 {
				t.Fatal(v, n, best, j, last)
			}
		}
	}
}
