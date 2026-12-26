// Package rowfrontier bounds one-pass row traversal costs for every
// number of nonempty starts. Its tree relaxations do not enforce paths.
package rowfrontier

import (
	"cmp"
	"slices"
)

// The costs in one call use the same fixed-point scale. The limits keep
// sums and differences in int64, including when costs are negative.
const (
	MaxRows = 65536
	MaxCost = 1 << 40
)

// Edge is a possible undirected connection between two ordinary vertices.
type Edge struct {
	U, V int
	Cost int64
}

// Merge records a non-root Kruskal edge and its saving over two separate
// roots at the moment its two components meet. Gain can be nonpositive.
type Merge struct {
	Edge
	Gain int64
}

// Forest contains an optimum for every feasible number of components.
// To obtain q edges, keep the first q merges and connect each resulting
// tree to the virtual root once, through its cheapest vertex.
type Forest struct {
	Separate int64
	Merges   []Merge // nonincreasing Gain
}

type union struct {
	parent   []int // negative size at a representative
	cheapest []int
	fees     []int64
}

func newUnion(fees []int64) union {
	u := union{make([]int, len(fees)), make([]int, len(fees)), fees}
	for i := range fees {
		u.parent[i], u.cheapest[i] = -1, i
	}
	return u
}

func (u union) find(i int) int {
	for u.parent[i] >= 0 {
		if j := u.parent[i]; u.parent[j] >= 0 {
			u.parent[i] = u.parent[j]
		}
		i = u.parent[i]
	}
	return i
}

func (u union) join(a, b int) (int64, bool) {
	a, b = u.find(a), u.find(b)
	if a == b {
		return 0, false
	}
	if u.parent[a] > u.parent[b] {
		a, b = b, a
	}
	u.parent[a] += u.parent[b]
	u.parent[b] = a
	x, y := u.cheapest[a], u.cheapest[b]
	if u.fees[x] > u.fees[y] || u.fees[x] == u.fees[y] && x > y {
		x, y = y, x
	}
	u.cheapest[a] = x
	return u.fees[y], true
}

func compare(a, b Edge) int {
	if c := cmp.Compare(a.Cost, b.Cost); c != 0 {
		return c
	}
	if c := cmp.Compare(a.U, b.U); c != 0 {
		return c
	}
	return cmp.Compare(a.V, b.V)
}

// Build uses one Kruskal pass without the virtual root. It reorders edges
// in place and does not retain edges or fees. An ordinary graph need not
// be connected. Every ordinary vertex has a finite root fee.
func Build(fees []int64, edges []Edge) Forest {
	n := len(fees)
	if n > MaxRows {
		panic("rowfrontier: too many vertices")
	}
	f := Forest{Merges: make([]Merge, 0, min(n, len(edges)))}
	for _, v := range fees {
		if v < -MaxCost || v > MaxCost {
			panic("rowfrontier: invalid root fee")
		}
		f.Separate += v
	}
	for _, e := range edges {
		if e.U < 0 || e.U >= n || e.V < 0 || e.V >= n || e.Cost < -MaxCost || e.Cost > MaxCost {
			panic("rowfrontier: invalid edge")
		}
	}
	u := newUnion(fees)
	slices.SortFunc(edges, compare)
	for _, e := range edges {
		if lost, ok := u.join(e.U, e.V); ok {
			f.Merges = append(f.Merges, Merge{e, lost - e.Cost})
		}
	}
	slices.SortFunc(f.Merges, func(a, b Merge) int {
		if c := cmp.Compare(b.Gain, a.Gain); c != 0 {
			return c
		}
		return compare(a.Edge, b.Edge)
	})
	return f
}

// degrees obtains a minimizing tree with q row edges and n-q root edges.
// Its non-root degrees include edges to the root.
func (f Forest) degrees(fees []int64, q int) []int {
	u := newUnion(fees)
	degree := make([]int, len(fees))
	cost := int64(0)
	expected := f.Separate
	for _, e := range f.Merges[:q] {
		if _, ok := u.join(e.U, e.V); !ok {
			panic("rowfrontier: cycle")
		}
		cost += e.Cost
		expected -= e.Gain
		degree[e.U]++
		degree[e.V]++
	}
	for i, v := range u.parent {
		if v < 0 {
			degree[u.cheapest[i]]++
			cost += fees[u.cheapest[i]]
		}
	}
	if cost != expected {
		panic("rowfrontier: inconsistent tree cost")
	}
	return degree
}
