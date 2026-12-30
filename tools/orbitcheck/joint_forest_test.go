package main

import (
	"slices"
	"testing"
)

// Full MST if q=0. Otherwise ignore root edges, stop at q real
// components, and append one arbitrary root edge per component.
func jointKruskal(n, q int, edges []jointEdge, weight []int) []int {
	id := make([]int, n+1)
	for i := range id {
		id[i] = i
	}
	var order, tree []int
	for j, e := range edges {
		if q == 0 || e.u != 0 {
			order = append(order, j)
		}
	}
	slices.SortStableFunc(order, func(i, j int) int {
		return weight[i] - weight[j]
	})
	for _, j := range order {
		if len(tree) == n-q {
			break
		}
		e := edges[j]
		u, v := id[e.u], id[e.v]
		if u == v {
			continue
		}
		tree = append(tree, j)
		for k, x := range id {
			if x == v {
				id[k] = u
			}
		}
	}
	if q > 0 {
		for j, e := range edges {
			if e.u == 0 && id[e.v] == e.v {
				tree = append(tree, j)
			}
		}
	}
	return tree
}

func TestJointSmallAlphabetForest(t *testing.T) {
	const m, n = 6, 10
	for _, signs := range []bool{false, true} {
		q := 4
		if signs {
			q = 7
		}
		edges := jointEdges(n, signs)
		for seed := range 16 {
			a := make([]int64, m*n)
			for j := range n {
				// Exclude all-zero columns. Seed zero is an exact
				// two-prototype matrix with repeated physical rows.
				pattern := 1 + (seed*17+j*23+j*j*seed)%63
				if seed == 0 {
					pattern = [...]int{7, 56, 63}[j%3]
				}
				for i := range m {
					a[i*n+j] = int64(pattern >> i & 1)
				}
			}
			diff := make([][]int64, len(edges))
			raw := make([]int, len(edges))
			for j, e := range edges {
				diff[j] = jointDiff(a, m, n, e)
				for _, v := range diff[j] {
					if v != 0 {
						raw[j]++
					}
				}
			}
			forest := jointKruskal(n, q, edges, raw)
			if len(forest) != n {
				t.Fatal("incomplete forest", signs, seed)
			}
			links, forestCost := 0, 0
			for _, j := range forest {
				if edges[j].u != 0 {
					links++
					forestCost += raw[j]
				}
			}
			if links != n-q {
				t.Fatal("incorrect component count", links, n-q)
			}
			miss := make([]int, len(edges))
			paid := make([]int, len(edges))
			price := make([]int, len(edges))
			for split := range 1 << (m - 1) {
				for j, e := range edges {
					miss[j], paid[j] = jointTerms(diff[j], split)
					price[j] = 2 * paid[j]
					if e.u != 0 {
						price[j]++
					}
				}
				// Compare against every split, not just the winning one.
				// A most frequent symbol minimizes misses and can always
				// be chosen to minimize the paid cost too (prefer 0).
				var rootMiss, rootPaid int
				for _, j := range forest {
					if edges[j].u == 0 {
						rootMiss += miss[j]
						rootPaid += paid[j]
					}
				}
				for _, weight := range [][]int{miss, price} {
					var optMiss, optPaid, optPrice int
					for _, j := range jointKruskal(n, 0, edges, weight) {
						optMiss += miss[j]
						optPaid += paid[j]
						optPrice += price[j]
					}
					if forestCost > 4*q*optMiss || rootMiss > q*optMiss || rootPaid > q*optPaid {
						t.Fatal("separate charges", seed, signs, split, forestCost, rootMiss, rootPaid, optMiss, optPaid)
					}
					if n-q+2*(forestCost+rootPaid) > (1+5*q)*optPrice ||
						forestCost+rootMiss > 5*q*optMiss {
						t.Fatal("joint bound", seed, signs, split)
					}
				}
			}
		}
	}
}

func TestJointRepeatedRows(t *testing.T) {
	// Two row types and two nonempty groups. Forcing both groups to
	// mix the types costs a factor growing with the multiplicity.
	for _, copies := range []int{2, 4, 8} {
		m := 2 * copies
		a := make([]int64, m*2)
		wrong := 0
		for i := range m {
			a[i*2+i/copies] = 1
			wrong |= (i % 2) << i
		}
		for _, signs := range []bool{false, true} {
			edges := jointEdges(2, signs)
			weight := make([]int, len(edges))
			for _, split := range []int{1<<copies - 1, wrong} {
				for j, e := range edges {
					_, p := jointTerms(jointDiff(a, m, 2, e), split)
					weight[j] = 2 * p
					if e.u != 0 {
						weight[j]++
					}
				}
				cost := 0
				for _, j := range jointKruskal(2, 0, edges, weight) {
					cost += weight[j]
				}
				if split == wrong && cost < 2*copies || split != wrong && cost != 4 {
					t.Fatal("duplicate types", copies, signs, split, cost)
				}
			}
		}
	}
}
