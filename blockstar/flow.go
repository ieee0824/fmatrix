package blockstar

import "math"

// An s-t cut chooses a row endpoint on the sink side and a column
// endpoint on the source side. Uncovered incidences are forbidden.
// Additional unary arcs price the direction of each assignment.
type arc struct {
	to, reverse int
	left        uint64
}
type network struct {
	edges              [][]arc
	level, next, queue []int
}

func graph(n int) network {
	return network{make([][]arc, n), make([]int, n), make([]int, n), make([]int, 0, n)}
}

func (g *network) edge(x, y int, cap uint64) {
	if cap == 0 {
		return
	}
	a, b := len(g.edges[x]), len(g.edges[y])
	g.edges[x] = append(g.edges[x], arc{y, b, cap})
	g.edges[y] = append(g.edges[y], arc{x, a, 0})
}

// Repeated level graphs and blocking flows. Keep the residual source
// side of the last BFS, which supplies the minimum cut. Use an explicit
// path to avoid recursion on long alternating chains.
func (g *network) cut() []int {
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
