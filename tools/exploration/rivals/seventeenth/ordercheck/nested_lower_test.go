package main

import (
	"math"
	"os"
	"slices"
	"testing"
)

// Lower bounds that allow arbitrary contiguous cuts and table direction.
// A demand is one sequence of fixed-weight subsets. price[d] bounds the
// total width of the distinct strips in which it occurs when the number
// of pieces exceeds the number of strips used by d. Only upper bounds in
// nested_test.go use the choice of cut widths.
type nestDemand struct {
	width, weight int
	price         []int64
}

func (v nestDemand) at(d int) int64 {
	if d >= len(v.price) {
		return 1
	}
	return v.price[d]
}

func (v nestDemand) need(m int64) int {
	d := 0
	for d < len(v.price) && v.price[d] > m {
		d++
	}
	return d
}

type nestBills map[[2]int][]int64

// Split all globally unique high transitions. Start with the low
// 2a-1 columns and the blocks with maximum column through n-2. Then
// peel off successive right-hand children of the last block.
// n>2a is necessary: otherwise the two extreme symbols coincide.
func (p nestBills) demands(n, a int) []nestDemand {
	var b []nestDemand
	add := func(w, k int) {
		q := p[[2]int{w, k}]
		if len(q) == 0 {
			panic("missing subproblem")
		}
		b = append(b, nestDemand{w, k, q})
	}
	add(2*a-1, a-1)
	for j := 2*a - 1; j < n-1; j++ {
		add(j, a-1)
	}
	for i := 1; i < a; i++ {
		add(n-i-1, a-i)
	}
	add(n-a, 0)
	return b
}

// Sorted prefix costs. If a requested number of components cannot fit,
// this branch is empty. Keep infinity well below MaxInt64 so additions
// of checked widths cannot wrap.
const nestImpossible int64 = math.MaxInt64 / 2

func nestTotals(b []nestDemand, d []int, drop1, drop2 int) []int64 {
	v := make([]int64, 0, len(b)+1)
	v = append(v, 0)
	for i, row := range b {
		if i != drop1 && i != drop2 {
			v = append(v, row.at(d[i]))
		}
	}
	slices.Sort(v)
	for i := 1; i < len(v); i++ {
		v[i] += v[i-1]
	}
	return v
}

func nestSum(v []int64, k int) int64 {
	if k < 1 {
		return 0
	}
	if k >= len(v) {
		return nestImpossible
	}
	return v[k]
}

// Refine the price of two demands that share a single strip.
// Mode 1 uses adjacent widths. Mode 2 allows gaps and different weights.
// The other alternatives charge an extra cycle, a new repetition or two components.
type nestPair struct {
	one, two         int64
	both, incH, incG []int64
}

func nestedPairs(b []nestDemand, d []int, mode int) []nestPair {
	var out []nestPair
	var need [64][32]int
	for i, v := range b {
		need[v.width][v.weight] = 1 + d[i]
	}
	inc := make([][]int64, len(b))
	bump := func(i int) []int64 {
		if inc[i] == nil {
			d[i]++
			inc[i] = nestTotals(b, d, -1, -1)
			d[i]--
		}
		return inc[i]
	}
	for i, H := range b {
		u := d[i]
		for j, G := range b {
			t := d[j]
			total := H.at(u) + G.at(t)
			var shared int64
			switch {
			case mode >= 2 && u == 0 && t == 0 && i < j:
				// Only one read per strip for each demand. In an
				// intersection any nonconstant coordinate varies
				// in both rows, up to interchanging zeros and ones.
				x := min(H.weight, G.weight)
				y := min(H.width-H.weight, G.width-G.weight)
				shared = total - nestedBinom[x+y][x]
			case t > 0 && G.weight == H.weight && H.width < G.width && (mode >= 2 || G.width == H.width+1):
				// First child P of G is another demand in this
				// problem. Its threshold applies to the new copy too.
				p, k := G.width-1, G.weight
				v := need[p][k] - 1
				s := 1 + t - v
				if v < 0 || s < 1 || s > k {
					continue
				}
				var w int64
				for _, P := range b {
					if P.width == p && P.weight == k {
						w = P.at(v)
						break
					}
				}
				shared = H.at(u) + min(w, nestedBinom[G.width-s][k-s])
			default:
				continue
			}
			if t == 0 && shared <= max(H.at(u), G.at(t)) {
				continue
			}
			out = append(out, nestPair{one: shared, two: total, both: nestTotals(b, d, i, j), incH: bump(i), incG: bump(j)})
		}
	}
	return out
}

func (p nestBills) lower(n, a int, mode int) []int64 {
	switch {
	case a == 0:
		return []int64{1}
	case a == 1:
		// No interior symbol occurs twice. At most d repeated singleton
		// endpoints can disappear inside strips.
		q := make([]int64, n)
		for i := range q {
			q[i] = int64(n - i)
		}
		return q
	case n == 2*a:
		// With d extra reads, each address can occur at most d+1 times.
		m := nestedBinom[n][a]
		return []int64{m, m / 2}
	}
	g := n - 2*a + 2
	b := p.demands(n, a)
	prices := make([]int64, g)
	for i := range prices {
		prices[i] = nestImpossible
	}
	var caps []int64
	for _, row := range b {
		caps = append(caps, row.price...)
	}
	slices.Sort(caps)
	d := make([]int, len(b))
	// Floor the maximum component width to the nearest listed price.
	// Required repetitions do not change between adjacent price levels.
	for _, m := range slices.Compact(caps) {
		extra := 0
		for i, v := range b {
			d[i] = v.need(m)
			extra += d[i]
			if extra >= g {
				break
			}
		}
		if extra >= g {
			continue
		}
		tot := nestTotals(b, d, -1, -1)
		var both []nestPair
		if mode > 0 {
			both = nestedPairs(b, d, mode)
		}
		for j := extra; j < g; j++ {
			// A graph with total excess j has at least len(b)-j
			// components, plus one per parallel edge and independent cycle.
			k := len(b) - j + extra
			bound := m + tot[k-1]
			if bound >= prices[j] {
				continue
			}
			for _, ac := range both {
				bound = max(bound, min(
					m+nestSum(ac.incH, k), m+nestSum(ac.incG, k),
					m+nestSum(tot, k), ac.one+nestSum(ac.both, k-1),
					ac.two+nestSum(ac.both, k-2)))
			}
			prices[j] = min(prices[j], bound)
		}
	}
	return prices
}

func TestNestedLower(t *testing.T) {
	end := 22
	if os.Getenv("FMATRIX_ORDER") == "full" {
		end = 63
	}
	counts := [3]int{}
	exact := [3]int{}
	firstGap := [3]string{}
	var lower = [3]nestBills{{}, {}, {}}
	for n := 1; n <= end; n++ {
		for a := 0; 2*a <= n; a++ {
			var upper []nestedChoice
			if a >= 2 {
				upper = nestedDP(n, a)
			}
			for mode, p := range lower {
				q := p.lower(n, a, mode)
				p[[2]int{n, a}] = q
				if a < 2 {
					continue
				}
				for j, w := range q {
					counts[mode]++
					if mode >= 1 && w < lower[mode-1][[2]int{n, a}][j] {
						t.Fatal("weaker", n, a, j, w)
					}
					limit := upper[j+1].words
					if w > limit || w <= 0 {
						t.Fatal("invalid bounds", n, a, j+1, w, limit)
					}
					if w == limit {
						exact[mode]++
						continue
					}
					if n <= 33 || mode >= 1 && n <= 38 || mode >= 2 && n <= 43 {
						t.Fatal("lost equality", n, a, j+1, w, limit)
					}
					if firstGap[mode] == "" {
						firstGap[mode] = "seen"
						t.Log("first gap", mode, n, a, j+1, w, limit, upper[j+1].cut)
					}
				}
			}
		}
	}
	t.Log("up to columns", end, "matched prices", exact, "of", counts)
}
