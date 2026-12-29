// Package mincut provides the residual cut used by the two block planners.
package mincut

import "math"

type arc struct {
	to, reverse int
	left        uint64
}

// Network has source 0 and sink 1. It is consumed by Cut.
type Network struct {
	Value              uint64 // cut capacity after Cut; callers bound the maximum flow
	edges              [][]arc
	level, next, queue []int
}

// New reserves n vertices including the two terminals.
func New(n int) Network {
	return Network{0, make([][]arc, n), make([]int, n), make([]int, n), make([]int, 0, n)}
}

// Node appends a vertex before the first Cut.
func (g *Network) Node() int {
	i := len(g.edges)
	g.edges = append(g.edges, nil)
	g.level = append(g.level, 0)
	g.next = append(g.next, 0)
	return i
}

// Add an arc with the given capacity and a distinct residual reverse arc.
func (g *Network) Add(x, y int, cap uint64) {
	if cap == 0 || x == y {
		return
	}
	a, b := len(g.edges[x]), len(g.edges[y])
	g.edges[x] = append(g.edges[x], arc{y, b, cap})
	g.edges[y] = append(g.edges[y], arc{x, a, 0})
}

// Cut returns positive labels on the source side and zero elsewhere.
// Repeated level graphs and blocking flows. Keep the residual source
// side of the last BFS, which supplies the minimum cut. Use an explicit
// path to avoid recursion on long alternating chains.
func (g *Network) Cut() []int {
	const source, sink = 0, 1
	for {
		clear(g.level)
		g.level[source] = 1
		g.queue = append(g.queue[:0], source)
		for i := 0; i < len(g.queue); i++ {
			x := g.queue[i]
			for _, e := range g.edges[x] {
				if e.left > 0 && g.level[e.to] == 0 {
					g.level[e.to] = 1 + g.level[x]
					g.queue = append(g.queue, e.to)
				}
			}
		}
		if g.level[sink] == 0 {
			return g.level
		}
		clear(g.next)
		path := append(g.queue[:0], source)
		for len(path) > 0 {
			x := path[len(path)-1]
			if x == sink {
				pushed := uint64(math.MaxUint64)
				for _, u := range path[:len(path)-1] {
					pushed = min(pushed, g.edges[u][g.next[u]].left)
				}
				for _, u := range path[:len(path)-1] {
					e := &g.edges[u][g.next[u]]
					e.left -= pushed
					g.edges[e.to][e.reverse].left += pushed
				}
				g.Value += pushed
				path = path[:1]
				continue
			}
			for g.next[x] < len(g.edges[x]) {
				e := g.edges[x][g.next[x]]
				if e.left > 0 && g.level[e.to] == g.level[x]+1 {
					break
				}
				g.next[x]++
			}
			if g.next[x] == len(g.edges[x]) {
				g.level[x] = 0
				path = path[:len(path)-1]
			} else {
				path = append(path, g.edges[x][g.next[x]].to)
			}
		}
	}
}

// Residual visits positive residual arcs after Cut. Each minimum
// cut is a source set excluding node 1 and closed under these arcs.
// Parallel arcs are not merged. The caller must not mutate the graph.
func (g *Network) Residual(visit func(u, v int)) int {
	for u, adj := range g.edges {
		for _, e := range adj {
			if e.left > 0 {
				visit(u, e.to)
			}
		}
	}
	return len(g.edges)
}
