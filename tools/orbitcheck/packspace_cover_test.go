package main

import (
	"math/bits"
	"slices"
	"testing"
)

// A fixed-layout check of the reduction in ORBIT_PACK_SPACE.md.
// All main examples have three set vertices and three elements.
// Price the actual generated coefficients, never an incidence label.
func spaceCoverInput(sets []int) spaceInput {
	const count = 6
	var p spaceInput
	for j := range sets {
		row := []int64{1, 1, 1, 128, 128, 128}
		row[j] = 0
		p.groups = append(p.groups, [][]int64{row})
	}
	var degree [count + 1]int
	guard := func(a, b int) {
		degree[a]++
		if b >= 0 {
			degree[b]++
		}
		f := func(v int) int64 {
			if v == a {
				return 100
			}
			if v == b {
				return -100
			}
			return 0
		}
		u, v := make([]int64, count), make([]int64, count)
		for j := range u {
			u[j] = f(j+1) - f(0)
			v[j] = -u[j]
		}
		p.groups = append(p.groups, [][]int64{u, v})
	}
	for a := 0; a <= count; a++ {
		for b := a + 1; b <= count; b++ {
			ok := a == 0 && b <= 3 || a > 0 && a <= 3 && b > 3 && sets[a-1]&(1<<(b-4)) != 0
			if !ok {
				guard(a, b)
			}
		}
	}
	guard(0, -1) // blocks negative signs between two real vertices
	deg := slices.Max(degree[:])
	for j := range degree {
		for degree[j] < deg {
			guard(j, -1)
		}
	}
	return p
}

// One bit for the bias and one per physical residual row. For a
// fixed tree use a DP over unions, independent of the anchor theorem.
type spaceMask [8]int

func spaceMaskBlank() spaceMask {
	var v spaceMask
	for i := range v {
		v[i] = spaceInf
	}
	return v
}

func spaceMaskEdge(e spaceArc, rows [][]int64) spaceMask {
	m := spaceMaskBlank()
	for b := int64(-128); b <= 127; b++ {
		mask, price := 0, 0
		for j := -1; j < len(rows); j++ {
			x := b
			if j >= 0 {
				x = e.diff(rows[j]) - b
			}
			if x != int64(int8(x)) {
				price = spaceInf
				break
			}
			if x != 0 {
				mask |= 1 << (j + 1)
				price++
				if x != 1 && x != -1 {
					price++
				}
			}
		}
		m[mask] = min(m[mask], price)
	}
	return m
}

func spaceCoverHistogram(p spaceInput) map[int]int {
	m, n, g := p.dims()
	var incoming [6][]spaceArc
	cache := map[spaceArc][]spaceMask{}
	for v := range n {
		for u := -n; u <= n; u++ {
			if u == v+1 || u == -v-1 {
				continue
			}
			e := spaceArc{u, v}
			for _, group := range p.groups {
				local := spaceMaskEdge(e, group)
				if slices.Min(local[:]) == spaceInf {
					break
				}
				cache[e] = append(cache[e], local)
			}
			if len(cache[e]) == g {
				incoming[v] = append(incoming[v], e)
			}
		}
	}
	out := map[int]int{}
	tree := make([]spaceArc, n)
	var visit func(int)
	visit = func(at int) {
		if at < n {
			for _, e := range incoming[at] {
				tree[at] = e
				visit(at + 1)
			}
			return
		}
		if !spaceRooted(tree) {
			return
		}
		price := 0
		for _, e := range tree {
			if e.parent != 0 {
				price += 8
			}
		}
		// Keep the all-zero-bias option separate until the label
		// charge becomes known, even on these forcing examples.
		noBias, withBias := 0, spaceInf
		for h := range g {
			dp := spaceMaskBlank()
			dp[0] = 0
			for _, e := range tree {
				next := spaceMaskBlank()
				for q, v := range dp {
					if v == spaceInf {
						continue
					}
					for r, w := range cache[e][h] {
						next[q|r] = min(next[q|r], v+w)
					}
				}
				dp = next
			}
			var group [2]int
			group[0], group[1] = spaceInf, spaceInf
			for q, v := range dp {
				group[q&1] = min(group[q&1], v+16*bits.OnesCount(uint(q)))
			}
			withBias = min(spaceInf, withBias+min(group[0], group[1]), noBias+group[1])
			noBias = min(spaceInf, noBias+group[0])
		}
		price += min(noBias, withBias+4*m)
		out[price]++
	}
	visit(0)
	return out
}

func TestPackSpaceCover(t *testing.T) {
	for _, tc := range []struct {
		sets              []int
		size, base, trees int
	}{
		{[]int{3, 5, 6}, 2, 943, 50},
		{[]int{7, 5, 1}, 1, 1271, 36},
		{[]int{1, 2, 4}, 3, 1151, 1},
	} {
		hist := spaceCoverHistogram(spaceCoverInput(tc.sets))
		count, best := 0, spaceInf
		for k, v := range hist {
			count += v
			best = min(best, k)
		}
		if count != tc.trees || best != tc.base+16*tc.size {
			t.Fatal(tc, hist)
		}
		if tc.size == 2 {
			for k, want := range map[int]int{975: 6, 987: 18, 991: 2, 999: 12, 1003: 6, 1015: 6} {
				if hist[k] != want {
					t.Fatal(hist)
				}
			}
		}
	}
}

func TestPackSpaceMarkers(t *testing.T) {
	for _, delta := range []int64{-1, 1, 2} {
		d := []int64{3 * delta, 3 * delta, 3 * delta, 3 * delta, 3 * delta, 3 * delta, 3 * delta, 3 * delta, 6 * delta}
		for _, w := range []int{1, 2, 4, 8} {
			for _, a := range []int{1, 2, 4, 8} {
				for _, b := range []int{1, 2, 4, 8} {
					x, y := spaceLayout{a, w, true}, spaceLayout{b, w, true}
					best := spaceLocal(d, x, y)
					if best < 2*(w+1) || (best == 2*(w+1)) != (a == 1 && b == 1) {
						t.Fatal(delta, w, a, b, best)
					}
					for z := int64(-128); z <= 127; z++ {
						exact := spaceBill(d, z, x, y) == 2*(w+1)
						if exact != (a == 1 && b == 1 && z == 3*delta) {
							t.Fatal("marker", z, delta, w, a, b)
						}
					}
				}
			}
		}
	}
}
