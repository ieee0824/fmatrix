package residual

import (
	"cmp"
	"math/bits"
	"slices"
)

// Graph describes admissible undirected edges. A vertex is a row of A
// or a column of B. Span divides the vertices into independent stripes;
// Radius bounds distance within each stripe. Zero means unrestricted.
// The zero root is always reachable. Signed also tries the scale -1.
type Graph struct {
	Span, Radius int
	Signed       bool
}

// A non-root edge may be traversed in either direction. The difference
// support is identical under reversal for both allowed signs.
type edge struct {
	u, v int32 // vertices 1..height; u=0 for direct storage
	neg  bool
	mask []uint64
}

type graph struct {
	h, d         int
	edges        []edge
	lower, upper []int64
}

func makeGraph(x []float32, h, d int, cols bool, opts Graph) graph {
	g := graph{h: h, d: d}
	if opts.Span == 0 {
		opts.Span = h
	}
	if opts.Radius == 0 {
		opts.Radius = h
	}
	elem := func(i, t int) float32 {
		if cols {
			return x[t*h+i]
		}
		return x[i*d+t]
	}
	add := func(i, j int, neg bool) {
		e := edge{u: int32(j + 1), v: int32(i + 1), neg: neg, mask: make([]uint64, 1+(d-1)/64)}
		for t := range d {
			v := elem(i, t)
			var y float32
			if j >= 0 {
				y = elem(j, t)
				if neg {
					y = -y
				}
				if !exact(v, y) {
					return
				}
			}
			if v != y {
				e.mask[t>>6] |= 1 << uint(t&63)
			}
		}
		g.edges = append(g.edges, e)
	}
	for i := range h {
		add(i, -1, false)
		for j, end := i-1, max(i-i%opts.Span, i-opts.Radius); j >= end; j-- {
			add(i, j, false)
			if opts.Signed {
				add(i, j, true)
			}
		}
	}
	g.bounds()
	return g
}

type vertexSet []int

func (s vertexSet) find(i int) int {
	for i != s[i] {
		s[i] = s[s[i]]
		i = s[i]
	}
	return i
}

type choice struct {
	forest
	count []int64
	links int64
}

// minimum implements Kruskal's algorithm with a stable edge-id tie break.
func (g *graph) minimum(w []int64, perValue, perLink int64) choice {
	type item struct {
		cost int64
		id   int
	}
	ranked := make([]item, len(g.edges))
	for i, e := range g.edges {
		var c int64
		if e.u != 0 {
			c = perLink
		}
		for j, v := range e.mask {
			for ; v != 0; v &= v - 1 {
				c += w[j*64+bits.TrailingZeros64(v)] + perValue
			}
		}
		ranked[i] = item{c, i}
	}
	slices.SortFunc(ranked, func(x, y item) int {
		if x.cost != y.cost {
			return cmp.Compare(x.cost, y.cost)
		}
		return cmp.Compare(x.id, y.id)
	})
	sets := make(vertexSet, g.h+1)
	adj := make([][]int, g.h+1)
	for i := range sets {
		sets[i] = i
	}
	s := choice{forest: forest{parent: make([]int32, g.h)}, count: make([]int64, g.d)}
	count := 0
	for _, it := range ranked {
		e := g.edges[it.id]
		if !sets.join(int(e.u), int(e.v)) {
			continue
		}
		if e.u != 0 {
			s.links++
		}
		for j, v := range e.mask {
			for ; v != 0; v &= v - 1 {
				s.count[j*64+bits.TrailingZeros64(v)]++
			}
		}
		adj[e.u] = append(adj[e.u], it.id)
		adj[e.v] = append(adj[e.v], it.id)
		count++
		if count == g.h {
			break
		}
	}
	// Orient the chosen tree outwards from the virtual zero vertex.
	queue := make([]uint32, 1, g.h+1)
	visited := make([]bool, g.h+1)
	visited[0] = true
	natural := true
	for pos := 0; pos < len(queue); pos++ {
		i := int32(queue[pos])
		for _, id := range adj[i] {
			e := g.edges[id]
			j := e.v
			if j == i {
				j = e.u
			}
			if visited[j] {
				continue
			}
			visited[j] = true
			queue = append(queue, uint32(j))
			if i > j {
				natural = false
			}
			link := i
			if e.neg {
				link = -link
			}
			s.parent[j-1] = link
		}
	}
	if !natural {
		s.order = make([]uint32, g.h)
		for i, v := range queue[1:] {
			s.order[i] = v - 1
		}
	}
	return s
}

// bounds computes the exact minimum and maximum number of residuals
// possible in each individual coordinate, not necessarily simultaneously.
// The rank of the zero-labelled subgraph is the largest number of free
// edges in a tree. Likewise the rank of its complement bounds paid edges.
// Every forest can be extended to a spanning tree in the original graph.
func (g *graph) bounds() {
	g.lower, g.upper = make([]int64, g.d), make([]int64, g.d)
	zero, one := make(vertexSet, g.h+1), make(vertexSet, g.h+1)
	for t := range g.d {
		for v := range zero {
			zero[v] = v
			one[v] = v
		}
		low, high := int64(g.h), int64(0)
		word, bit := t>>6, uint64(1)<<(t&63)
		for _, e := range g.edges {
			if e.mask[word]&bit == 0 {
				if zero.join(int(e.u), int(e.v)) {
					low--
				}
			} else if one.join(int(e.u), int(e.v)) {
				high++
			}
		}
		g.lower[t], g.upper[t] = low, high
	}
}

func (s vertexSet) join(i, j int) bool {
	x, y := s.find(i), s.find(j)
	if x == y {
		return false
	}
	s[y] = x
	return true
}
