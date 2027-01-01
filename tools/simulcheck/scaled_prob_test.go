package main

import (
	"math"
	"testing"
)

// Probability of |X+b(Y+cZ)| >= limit in exact integer arithmetic.
// Conditional on the number of nonzeros n in a left row, X,Y,Z are
// independent sums of n trits. Only two small bands need enumeration.
func scaledRootProbability(k, b, c, limit int) float64 {
	if k < 0 || b < 1 || c < 1 || limit < 1 {
		panic("probability shape")
	}
	weights := make([]float64, k+1)
	weights[0] = 1
	for i := range k {
		for j := i + 1; j > 0; j-- {
			weights[j] = (weights[j] + 2*weights[j-1]) / 3
		}
		weights[0] /= 3
	}
	mid := k + 1
	p, tail := make([]float64, 2*k+3), make([]float64, k+1)
	p[mid] = 1
	ceil := func(a, b int) int {
		if a <= 0 {
			return a / b
		}
		return (a + b - 1) / b
	}
	total := 0.0
	for n := 0; n <= k; n++ {
		if n > 0 {
			last := 0.0
			for i := mid - n; i <= mid+n; i++ {
				last, p[i] = p[i], (last+p[i]+p[i+1])/3
			}
		}
		sum := 0.0
		for i := n; i >= 0; i-- {
			sum += p[mid+i]
			tail[i] = sum
		}
		above := func(t int) float64 {
			if t > n {
				return 0
			}
			if t <= -n {
				return 1
			}
			if t < 0 {
				return 1 - tail[1-t]
			}
			return tail[t]
		}
		lo, hi := ceil(limit-(b+1)*n, b*c), ceil(limit+(b+1)*n, b*c)
		prob := above(hi)
		for z := max(-n, lo); z <= n && z < hi; z++ {
			rest := limit - z*b*c
			a, d := ceil(rest-n, b), ceil(rest+n, b)
			row := above(d)
			for y := max(a, -n); y <= n && y < d; y++ {
				row += p[mid+y] * above(rest-b*y)
			}
			prob += p[mid+z] * row
		}
		total += 2 * weights[n] * prob
	}
	return total
}

func TestScaledRootProbability(t *testing.T) {
	for _, bc := range [][2]int{{1, 1}, {2, 3}, {7, 2}} {
		b, c := bc[0], bc[1]
		for k := 1; k <= 3; k++ {
			freq := map[int]int{0: 1}
			for range k {
				next := map[int]int{}
				for x := -1; x <= 1; x++ {
					for y := -1; y <= 1; y++ {
						for z := -1; z <= 1; z++ {
							for a := -1; a <= 1; a++ {
								for value, n := range freq {
									next[value+a*(x+b*(y+c*z))] += n
								}
							}
						}
					}
				}
				freq = next
			}
			for threshold := 1; threshold <= k*(1+b+b*c)+1; threshold++ {
				count, total := 0, 0
				for x, n := range freq {
					total += n
					if oddAbs(x) >= threshold {
						count += n
					}
				}
				want := float64(count) / float64(total)
				got := scaledRootProbability(k, b, c, threshold)
				if math.Abs(got-want) > 1e-13 {
					t.Fatal(k, b, c, threshold, got, want)
				}
			}
		}
	}
}

// All full ordered binary trees, all signs, and several unequal
// magnitudes. The exact event on any tree lies between the exact
// root event and twice that event. No independence of nodes is used.
func TestScaledTreeProbability(t *testing.T) {
	type pair struct{ a, b int }
	var trees func(int, int) [][]pair
	trees = func(lo, hi int) [][]pair {
		if hi-lo == 1 {
			return [][]pair{{{lo, hi}}}
		}
		var out [][]pair
		for mid := lo + 1; mid < hi; mid++ {
			for _, l := range trees(lo, mid) {
				for _, r := range trees(mid, hi) {
					z := append(append([]pair(nil), l...), r...)
					out = append(out, append(z, pair{lo, hi}))
				}
			}
		}
		return out
	}
	for _, v := range [][]int{{1, 1}, {2, 0, 4, 1}, {5, 1, 3, 0, 8, 1, 4}, {1, 1, 1, 1, 1, 1, 1, 1}} {
		n := len(v)
		for _, tree := range trees(0, n) {
			var peak, root [32]int
			for mask := range 1 << n {
				var prefix [9]int
				for i, x := range v {
					prefix[i+1] = prefix[i] + x*(1-2*(mask>>i&1))
				}
				mx := 0
				for _, w := range tree {
					mx = max(mx, oddAbs(prefix[w.b]-prefix[w.a]))
				}
				peak[mx]++
				root[oddAbs(prefix[n])]++
			}
			a, b := 0, 0
			for t0 := len(peak) - 1; t0 >= 1; t0-- {
				a += peak[t0]
				b += root[t0]
				if a < b || a > 2*b {
					t.Fatal(v, t0, a, b)
				}
			}
		}
	}
}

func TestScaledRisk(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152} {
		for _, stress := range []bool{false, true} {
			v := scaledChoice(k, stress)
			risk := scaledRootProbability(k, v.b, v.c, 1<<24) * 1536 * 512
			if !stress && (risk < 0 || risk > .103) || stress && (risk < 30 || risk > 500) {
				t.Fatal(k, risk)
			}
			t.Logf("K=%d b=%d c=%d expected bad main range [%.9g, %.9g]", k, v.b, v.c, risk, 2*risk)
		}
	}
}
