package main

import (
	"math/bits"
	"os"
	"slices"
	"testing"
)

type corner struct{ u, v int }

func cSmall(n, k int) int {
	if k < 0 || n < k {
		return 0
	}
	return binomial(n, k)
}
func (c corner) word() []int {
	var out []int
	for i := 0; i < 1<<(c.u+c.v); i++ {
		if bits.OnesCount(uint(i)) == c.u {
			out = append(out, i)
		}
	}
	return out
}

// A translation vanishes from adjacent differences. Compute a longest
// common substring directly, including both orientations and signs,
// without using any binomial bounds on intersections.
func overlapWord(x, y []int) int {
	best := 1
	for rot := 0; rot < 2; rot++ {
		for neg := 0; neg < 2; neg++ {
			r := make([]int, len(y))
			for i := 1; i < len(x); i++ {
				for j := len(y) - 1; j >= 1; j-- {
					a, b := y[j-1], y[j]
					if neg != 0 {
						a, b = b, a
					}
					if a&^b == x[i-1]&^x[i] && b&^a == x[i]&^x[i-1] {
						r[j] = r[j-1] + 1
						best = max(best, 1+r[j])
					} else {
						r[j] = 0
					}
				}
			}
		}
		slices.Reverse(y)
	}
	return best
}

// Join one edge per interval to the previous interval ending latest.
// The maximum spanning tree bounds how many words could be shared.
func tableLower(mask int, size []int, overlap [][]int) int {
	var maxLink [32]int
	cost := 0
	for mask != 0 {
		k := bits.TrailingZeros(uint(mask))
		for z := mask; z != 0; z &= z - 1 {
			h := bits.TrailingZeros(uint(z))
			if maxLink[h] > maxLink[k] {
				k = h
			}
		}
		cost += size[k] - maxLink[k]
		mask &^= 1 << k
		for z := mask; z != 0; z &= z - 1 {
			h := bits.TrailingZeros(uint(z))
			maxLink[h] = max(maxLink[h], overlap[k][h])
		}
	}
	return cost
}

// Do not require the two occurrences of the same shape at distinct
// tree nodes to make the same stop decision. Keys are sets of all
// non-singleton intervals the resulting table must serve.
func stopSets(x, y int, pos map[corner]int, memo map[corner]map[int]int) map[int]int {
	c := corner{min(x, y), max(x, y)}
	if saved := memo[c]; saved != nil {
		return saved
	}
	if c.u == 0 {
		return map[int]int{0: 1}
	}
	m := map[int]int{1 << pos[c]: 1}
	left := stopSets(x-1, y, pos, memo)
	right := stopSets(x, y-1, pos, memo)
	for a, u := range left {
		for b, v := range right {
			mask := a | b
			if m[mask] == 0 || m[mask] > u+v {
				m[mask] = u + v
			}
		}
	}
	memo[c] = m
	return m
}

func contourCost(width []int) int {
	if len(width) == 0 {
		return 0
	}
	w := 1
	for i, l := range width {
		w += binomial(l-1, i+1)
	}
	return w
}

func contourCount(n, a int, width []int) int {
	m := binomial(n, a)
	for i, p := range width {
		u := i + 1
		for l := 2 * u; l <= p; l++ {
			m -= cSmall(n-l, a-u)
			if l != 2*u {
				m -= cSmall(n-l, a-l+u)
			}
		}
	}
	return m
}

func visitContours(n, a int, visit func([]int)) {
	var grow func([]int, int)
	grow = func(width []int, v int) {
		visit(width)
		u := len(width) + 1
		if u > a {
			return
		}
		for d := u; d <= v; d++ {
			grow(append(width, u+d), d)
		}
	}
	grow(nil, n-a)
}

func TestAllStops(t *testing.T) {
	limit := 7
	if os.Getenv("FMATRIX_ORDER") == "full" {
		limit = 9
	}
	sets, visits, checks := 0, 0, 0
	for n := 2; n <= limit; n++ {
		for a := 1; 2*a <= n; a++ {
			var cells []corner
			pos := map[corner]int{}
			var words [][]int
			var size []int
			for u := 1; u <= a; u++ {
				for v := u; v <= n-a; v++ {
					c := corner{u, v}
					pos[c] = len(cells)
					cells = append(cells, c)
					words = append(words, c.word())
					size = append(size, len(words[len(words)-1]))
				}
			}
			cross := make([][]int, len(cells))
			for i, x := range words {
				cross[i] = make([]int, len(cells))
				for j, y := range words[:i] {
					cross[i][j] = overlapWord(x, y)
					cross[j][i] = cross[i][j]
				}
			}
			stops := stopSets(a, n-a, pos, map[corner]map[int]int{})
			free := make([]int, binomial(n, a)+1)
			byWidth := make([]int, len(free))
			for i := range free {
				free[i] = len(free)
				byWidth[i] = len(free)
			}
			for mask, num := range stops {
				sets++
				w := tableLower(mask, size, cross)
				var width []int
				for i, c := range cells {
					if mask&(1<<i) == 0 {
						continue
					}
					for len(width) < c.u {
						width = append(width, 0)
					}
					for j := 0; j < c.u; j++ {
						width[j] = max(width[j], j+1+c.v)
					}
				}
				if contourCost(width) != w || contourCount(n, a, width) > num {
					t.Fatal("closure", n, a, mask, width, w, num)
				}
				free[w] = min(free[w], num)
			}
			visitContours(n, a, func(width []int) {
				visits++
				k := contourCost(width)
				byWidth[k] = min(byWidth[k], contourCount(n, a, width))
			})
			for i := range free {
				if i > 0 {
					free[i] = min(free[i-1], free[i])
					byWidth[i] = min(byWidth[i-1], byWidth[i])
				}
				if free[i] != byWidth[i] {
					t.Fatal(n, a, i, free[i], byWidth[i])
				}
				checks++
			}
		}
	}
	t.Log("unrestricted sets, contours, budgets", sets, visits, checks)
}

// Enumerate every feasible width vector through the whole 22 by 11
// slice; this also covers budgets between ratio thresholds.
func TestContourFrontier(t *testing.T) {
	end := 14
	if os.Getenv("FMATRIX_ORDER") == "full" {
		end = 22
	}
	shapes, seen, slopes := 0, 0, 0
	for n := 2; n <= end; n++ {
		for a := 1; 2*a <= n; a++ {
			shapes++
			q := n - a
			// An increment is either adding (u,u) for the first time,
			// or extending its second coordinate by one.
			charge := func(u, v int) (int, int) {
				w := binomial(u+v-2, u-1)
				s := cSmall(n-u-v, a-u)
				if v == u {
					w = binomial(2*u-1, u)
				} else {
					s += cSmall(n-u-v, a-v)
				}
				return s, w
			}
			for u := 1; u <= a; u++ {
				for v := u; v <= q; v++ {
					s, w := charge(u, v)
					for _, e := range []corner{{u + 1, v}, {u, v + 1}} {
						if e.u > e.v || e.u > a || e.v > q {
							continue
						}
						h, b := charge(e.u, e.v)
						if s*b < h*w {
							t.Fatal("price rose", n, a, u, v, s, w, h, b)
						}
						slopes++
					}
				}
			}
			want := [...]int{200, 256, 386, 476, 512, 638}
			best := [len(want)]int{}
			for i := range best {
				best[i] = binomial(n, a)
			}
			count := 0
			visitContours(n, a, func(width []int) {
				count++
				cost := contourCost(width)
				byFormula := contourCount(n, a, width)
				// Recount using Pascal's tree rather than subtracted
				// internal-node multiplicities.
				var rows [23][12]int
				for l := 0; l <= n; l++ {
					for k := 0; k <= min(l, a); k++ {
						j := min(k, l-k)
						if j == 0 || j <= len(width) && l <= width[j-1] {
							rows[l][k] = 1
						} else {
							rows[l][k] = rows[l-1][k] + rows[l-1][k-1]
						}
					}
				}
				if rows[n][a] != byFormula {
					t.Fatal("count", n, a, width, byFormula, rows[n][a])
				}
				for i, w := range want {
					if cost <= w {
						best[i] = min(best[i], byFormula)
					}
				}
			})
			exp := 0
			for i := 0; i <= a; i++ {
				exp += binomial(q, i)
			}
			if exp != count {
				t.Fatal("missed shapes", n, a, count, exp)
			}
			if n == 22 && a == 11 {
				t.Log("22/11 minimum runs", want, best)
				if best != [6]int{6602, 5018, 3896, 3302, 2972, 2048} {
					t.Fatal("budgets", best)
				}
			}
			seen += count
		}
	}
	t.Log("shapes, width vectors, neighboring price tests", shapes, seen, slopes)
}
