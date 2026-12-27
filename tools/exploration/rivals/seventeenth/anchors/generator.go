// Generate a coloured core in the order of its intrinsic activation layers.
// All original red points are vertices 0..r-1, the other roots are blue.
// The blue roots are exactly the closure for the threshold-two rule.
package main

import "math/bits"

const (
	bound  = 20
	maxRed = 9
)

type graph [bound]uint32
type perm [bound]byte
type visitor func(*graph, int)
type enumerator struct {
	red, minBlue, maxBlue int
	visit                 visitor
	prefixes              [bound + 1]int64
}

func prefix(n int) uint32 { return (1 << n) - 1 }
func pop(x *uint32) int {
	i := bits.TrailingZeros32(*x)
	*x &= *x - 1
	return i
}
func (g *graph) neighbours(z uint32) uint32 {
	var out uint32
	for z != 0 {
		out |= g[pop(&z)]
	}
	return out
}
func (g *graph) close2(i int) uint32 {
	return (1 << i) | g[i] | g.neighbours(g[i])
}
func (g *graph) connected(n int) bool {
	seen, front := uint32(1), uint32(1)
	for front != 0 {
		front = g.neighbours(front) &^ seen
		seen |= front
	}
	return seen == prefix(n)
}

func image(s uint32, p *perm) uint32 {
	var v uint32
	for s != 0 {
		v |= 1 << p[pop(&s)]
	}
	return v
}

// Check lexicographic minimality of a sorted collection of sets under
// all automorphisms of the previous layers. This is hereditary in a
// sorted prefix: adding more image sets cannot increase an order statistic.
func comparison(list []uint32, p *perm) int {
	var a [bound]uint32
	for i, v := range list {
		z := image(v, p)
		if z < list[0] {
			return -1
		}
		j := i
		for j > 0 && a[j-1] > z {
			a[j] = a[j-1]
			j--
		}
		a[j] = z
	}
	for i, v := range list {
		if a[i] < v {
			return -1
		}
		if a[i] > v {
			return 1
		}
	}
	return 0
}
func canonical(list []uint32, autos []perm) bool {
	for i := range autos {
		if comparison(list, &autos[i]) < 0 {
			return false
		}
	}
	return true
}

// A blue vertex is determined by its earlier neighbours. Two equal
// neighbourhoods of size >=2 would create a forbidden four-cycle.
// Consequently every automorphism lifts uniquely, or not at all.
// The identity is implicit throughout.
func stabilizer(list []uint32, autos []perm, base int) []perm {
	var out []perm
	for a := range autos {
		p := autos[a]
		if comparison(list, &p) != 0 {
			continue
		}
		if base >= 0 {
			for j, v := range list {
				z := image(v, &p)
				for i, w := range list {
					if z == w {
						p[base+j] = byte(base + i)
						break
					}
				}
			}
		}
		out = append(out, p)
	}
	return out
}

// Enumerate red graphs in increasing degree order. Within equal-degree
// cells keep the least adjacency matrix, and every nonidentity symmetry.
func redGraphs(n, edges int, visit func(*graph, []perm)) {
	var deg, need [bound]int
	var g graph
	var label func(int, int)
	label = func(at, left int) {
		if at < n {
			lo := 0
			if at != 0 {
				lo = deg[at-1]
			}
			for d := lo; d < n && d*(n-at) <= left; d++ {
				if left-d > (n-1)*(n-at-1) {
					continue
				}
				deg[at] = d
				label(at+1, left-d)
			}
			return
		}
		if left != 0 {
			return
		}
		var perms []perm
		var pi perm
		var order func(int, uint32, bool)
		order = func(i int, used uint32, different bool) {
			if i == n {
				if different {
					perms = append(perms, pi)
				}
				return
			}
			for j := 0; j < n; j++ {
				if used&(1<<j) == 0 && deg[j] == deg[i] {
					pi[i] = byte(j)
					order(i+1, used|(1<<j), different || i != j)
				}
			}
		}
		order(0, 0, false)
		check := func() {
			var autos []perm
			for i := range perms {
				p := &perms[i]
				var inverse perm
				for j := 0; j < n; j++ {
					inverse[p[j]] = byte(j)
				}
				same := true
				for v := range n {
					w := image(g[inverse[v]], p)
					if w < g[v] {
						return
					}
					if w > g[v] {
						same = false
						break
					}
				}
				if same {
					autos = append(autos, *p)
				}
			}
			visit(&g, autos)
		}
		need = deg
		var link func(int, int)
		link = func(i, start int) {
			if i == n {
				check()
				return
			}
			if need[i] == 0 {
				link(i+1, i+2)
				return
			}
			for j := start; j <= n-need[i]; j++ {
				if need[j] == 0 {
					continue
				}
				need[j]--
				need[i]--
				g[i] |= 1 << j
				g[j] |= 1 << i
				link(i, j+1)
				g[i] &^= 1 << j
				g[j] &^= 1 << i
				need[i]++
				need[j]++
			}
		}
		link(0, 1)
	}
	label(0, 2*edges)
}

// A blue point of d earlier neighbours costs d-1 units of the budget,
// an edge inside a layer costs one. The budget starts at r-1+q-e_red.
func (e *enumerator) start(g *graph, cost int, autos []perm) {
	if cost == 0 {
		if e.minBlue == 0 && g.connected(e.red) {
			e.visit(g, e.red)
		}
		return
	}
	if cost >= e.minBlue && e.maxBlue > 0 {
		e.layer(g, 0, e.red, e.red, cost, autos)
	}
}

// The vertices in [prev,base) form the preceding layer. At most
// one earlier neighbour may be in [0,prev), otherwise this point
// would have activated sooner. Current-layer edges are added later.
func (e *enumerator) layer(g *graph, prev, base, n, cost int, autos []perm) {
	e.prefixes[n]++
	if n > base {
		lifted := stabilizer(g[base:n], autos, base)
		var edges [bound]uint32
		e.within(g, base, n, cost, lifted, edges[:0])
	}
	if cost < 1 || n >= e.red+e.maxBlue || n+cost < e.red+e.minBlue {
		return
	}
	var lower uint32
	if n > base {
		lower = g[n-1]
	}
	var allowed [bound]uint32
	for j := 1; j < base; j++ {
		allowed[j] = prefix(j) &^ g.close2(j)
	}
	extra := min(cost-1, n+cost-e.red-e.minBlue)
	var grow func(uint32, uint32, int)
	grow = func(chosen, pool uint32, size int) {
		if chosen|pool <= lower {
			return
		}
		if size >= 2 && chosen > lower {
			g[n] = chosen
			if canonical(g[base:n+1], autos) {
				for s := chosen; s != 0; {
					g[pop(&s)] |= 1 << n
				}
				e.layer(g, prev, base, n+1, cost+1-size, autos)
				for s := chosen; s != 0; {
					g[pop(&s)] &^= 1 << n
				}
			}
			g[n] = 0
		}
		if size >= extra+2 {
			return
		}
		// Add the maximum unused element of the next subset. All
		// previously chosen elements are larger than this one.
		for pool != 0 {
			j := pop(&pool)
			if j < prev && size == 0 {
				continue
			}
			q := allowed[j]
			// Candidate next bits are smaller than j and must be
			// available against every vertex already in the subset.
			for s := chosen; s != 0; {
				q &= allowed[pop(&s)]
			}
			if j < prev {
				q = 0
			}
			grow(chosen|(1<<j), q, size+1)
		}
	}
	grow(0, prefix(base), 0)
}

// Edges between vertices activated simultaneously are optional. Their
// unordered set is canonicalized using the incoming-neighbourhood group.
func (e *enumerator) within(g *graph, base, n, cost int, autos []perm, list []uint32) {
	if cost == 0 {
		if n >= e.red+e.minBlue && g.connected(n) {
			e.visit(g, n)
		}
		return
	}
	if n+cost < e.red+e.minBlue {
		return
	}
	if n < e.red+e.maxBlue {
		next := autos
		if len(list) != 0 {
			next = stabilizer(list, autos, -1)
		}
		e.layer(g, base, n, n, cost, next)
	}
	if n+cost == e.red+e.minBlue {
		return
	}
	var lower uint32
	if len(list) > 0 {
		lower = list[len(list)-1]
	}
	for v := base + 1; v < n; v++ {
		// This closes an edge, while adding a new vertex makes a
		// two-edge path. Here the previous distance must exceed three.
		near := g.close2(v)
		for z := prefix(v) &^ prefix(base) &^ (near | g.neighbours(near)); z != 0; {
			u := pop(&z)
			edge := uint32(1<<u | 1<<v)
			if edge <= lower {
				continue
			}
			ext := append(list, edge)
			if !canonical(ext, autos) {
				continue
			}
			g[u] |= 1 << v
			g[v] |= 1 << u
			e.within(g, base, n, cost-1, autos, ext)
			g[u] &^= 1 << v
			g[v] &^= 1 << u
		}
	}
}
