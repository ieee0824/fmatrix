package main

import "container/heap"

// At each event i there is a time vertex i and a value vertex n+i.
// Following consecutive value arcs avoids paying to re-enter a run.
// With g gaps the secondary objective is to minimize misses among
// equal-cost plans, by multiplying the primary objective by g+1.
func (t *trace) optimal(fast int, p prices) []bool {
	n := len(t.events)
	hot := make([]bool, n)
	if fast == 0 || fast >= t.peak {
		for i, j := range t.next {
			hot[i] = fast > 0 && j >= 0
		}
		return hot
	}

	gaps := int64(n - t.values)
	entry := p.forward * (gaps + 1)
	saving := (p.forward+2*p.transpose)*(gaps+1) + 1
	g := make(network, 2*n)
	at := make([]int, n)
	potential := make([]int64, 2*n)
	for i, j := range t.next {
		// Initial feasible potentials: shortest distances from a
		// virtual zero-cost source, in chronological order. Local
		// entry and exit form only a nonnegative cycle.
		if t.prev[i] >= 0 {
			g.add(n+i, i, 1, 0)
			potential[i] = min(potential[i], potential[n+i])
		}
		if i+1 < n {
			g.add(i, i+1, fast, 0)
			potential[i+1] = min(potential[i+1], potential[i])
		}
		if j < 0 {
			continue
		}
		g.add(i, n+i, 1, entry)
		potential[n+i] = min(potential[n+i], potential[i]+entry)
		cost := -saving
		if t.prev[i] < 0 {
			cost -= entry
		}
		if t.next[j] < 0 {
			cost -= entry
		}
		at[i] = len(g[n+i])
		g.add(n+i, n+j, 1, cost)
		potential[n+j] = min(potential[n+j], potential[n+i]+cost)
	}

	extra := g.send(0, n-1, fast, potential)
	for i, j := range t.next {
		hot[i] = j >= 0 && g[n+i][at[i]].cap == 0
	}
	misses, runs := t.counts(hot)
	if saving*gaps+entry*int64(t.values)+extra != saving*int64(misses)+entry*int64(runs) {
		panic("transfers: inconsistent flow objective")
	}
	return hot
}

type arc struct {
	to, back, cap int
	cost          int64
}

type network [][]arc

func (g network) add(from, to, capacity int, cost int64) {
	forward := arc{to, len(g[to]), capacity, cost}
	reverse := arc{from, len(g[from]), 0, -cost}
	g[from] = append(g[from], forward)
	g[to] = append(g[to], reverse)
}

type point struct {
	node int
	dist int64
}

type frontier []point

func (f frontier) Len() int { return len(f) }
func (f frontier) Less(i, j int) bool {
	if f[i].dist != f[j].dist {
		return f[i].dist < f[j].dist
	}
	return f[i].node < f[j].node
}
func (f frontier) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *frontier) Push(p any)   { *f = append(*f, p.(point)) }
func (f *frontier) Pop() any {
	n := len(*f) - 1
	p := (*f)[n]
	*f = (*f)[:n]
	return p
}

// Successive shortest augmenting paths in the residual graph.
// Dijkstra runs to completion so all reachable potentials are updated.
func (g network) send(source, sink, units int, potential []int64) int64 {
	const inf = int64(1 << 60)
	dist := make([]int64, len(g))
	parent := make([]int, len(g))
	index := make([]int, len(g))
	var q frontier
	var total int64
	for range units {
		for i := range dist {
			dist[i] = inf
		}
		dist[source] = 0
		heap.Push(&q, point{source, 0})
		for q.Len() > 0 {
			u := heap.Pop(&q).(point)
			if u.dist != dist[u.node] {
				continue
			}
			for k, e := range g[u.node] {
				if e.cap == 0 {
					continue
				}
				step := e.cost + potential[u.node] - potential[e.to]
				if step < 0 {
					panic("transfers: negative reduced cost")
				}
				d := u.dist + step
				if d < dist[e.to] {
					dist[e.to] = d
					parent[e.to], index[e.to] = u.node, k
					heap.Push(&q, point{e.to, d})
				}
			}
		}
		if dist[sink] == inf {
			panic("transfers: time path unavailable")
		}
		for i, d := range dist {
			if d < inf {
				potential[i] += d
			}
		}
		for i := sink; i != source; i = parent[i] {
			e := &g[parent[i]][index[i]]
			total += e.cost
			e.cap--
			g[i][e.back].cap++
		}
	}
	return total
}
