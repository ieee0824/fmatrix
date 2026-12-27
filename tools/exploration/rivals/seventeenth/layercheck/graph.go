// Independent check of the three comparisons in CONTRACTIONS, `15.
// The simulation is deliberately small. Distances to initial red vertices
// suffice for the comparisons. The move oracle only knows the actual edges.
package main

import (
	"math/bits"
	"slices"
)

const maxRed = 8
const maxNodes = 15

type graph struct {
	r, n int
	adj  [maxNodes]uint16
}

func (g *graph) connect(a, b int) {
	if a == b || a >= g.n || b >= g.n {
		panic("invalid edge")
	}
	g.adj[a] |= 1 << b
	g.adj[b] |= 1 << a
}

func (q graph) attach(leaves []int) graph {
	if len(leaves) != q.n {
		panic("wrong number of parents")
	}
	for z, n := range leaves {
		for range n {
			q.n++
			q.connect(z, q.n-1)
		}
	}
	return q
}

// Use legal moves only. Every occupied site can move to any vacant neighbor.
func (g graph) farthest() int {
	start := uint16(1<<g.r - 1)
	queue := []uint16{start}
	depth := make([]int, 1<<g.n)
	depth[start] = 1
	for pos := 0; pos < len(queue); pos++ {
		s := queue[pos]
		for used := s; used != 0; used &= used - 1 {
			a := bits.TrailingZeros16(used)
			for free := g.adj[a] &^ s; free != 0; free &= free - 1 {
				next := (s &^ (1 << a)) | (free & -free)
				if depth[next] == 0 {
					depth[next] = depth[s] + 1
					queue = append(queue, next)
				}
			}
		}
	}
	want := 1
	for i := 1; i <= g.r; i++ {
		want = want * (g.n + 1 - i) / i
	}
	if want != len(queue) {
		panic("unreachable set")
	}
	return depth[queue[len(queue)-1]] - 1
}

// Coordinates after r are zero, including in map keys.
type vector [maxRed]uint8
type profile struct {
	red, blue []vector
	depth     int
}

func (g graph) profile() (profile, bool) {
	if g.r > maxRed || g.r < 2 || g.n < g.r || g.n > maxNodes {
		panic("graph out of range")
	}
	dist := make([]vector, g.n)
	for x := 0; x < g.r; x++ {
		seen, level := uint16(0), uint16(1<<x)
		for i := uint8(0); level != 0; i++ {
			var next uint16
			seen |= level
			for ; level != 0; level &= level - 1 {
				y := bits.TrailingZeros16(level)
				dist[y][x] = i
				next |= g.adj[y]
			}
			level = next &^ seen
		}
		if bits.OnesCount16(seen) != g.n {
			return profile{}, false
		}
	}
	return profile{dist[:g.r], dist[g.r:], g.farthest()}, true
}

func (g graph) must() profile {
	p, ok := g.profile()
	if !ok {
		panic("disconnected")
	}
	return p
}

func (p profile) key() [maxNodes]vector {
	var k [maxNodes]vector
	copy(k[:], p.red)
	a := k[len(p.red) : len(p.red)+len(p.blue)]
	copy(a, p.blue)
	slices.SortFunc(a, func(x, y vector) int { return slices.Compare(x[:], y[:]) })
	return k
}

func covers(v, t vector) bool {
	for i, x := range t {
		if v[i] < x {
			return false
		}
	}
	return true
}

func compatible(g, k profile) bool {
	if len(g.red) != len(k.red) {
		return false
	}
	for x, w := range k.red {
		if !covers(g.red[x], w) {
			return false
		}
	}
	return true
}

func above(cols []vector, t vector) int {
	n := 0
	for _, w := range cols {
		if covers(w, t) {
			n++
		}
	}
	return n
}

func meet(a, b vector) vector {
	for x := range a {
		a[x] = min(a[x], b[x])
	}
	return a
}

// Test (29) directly at all nonempty componentwise minima of K columns.
func subsets(g, k profile) bool {
	for s := 1; s < 1<<len(k.blue); s++ {
		t := k.blue[bits.TrailingZeros(uint(s))]
		for a := s & (s - 1); a != 0; a &= a - 1 {
			t = meet(t, k.blue[bits.TrailingZeros(uint(a))])
		}
		if above(g.blue, t) < min(len(g.red), above(k.blue, t)) {
			return false
		}
	}
	return true
}

// Test (30) on the core supplied by the caller, without instantiating K.
func linear(g, q profile, leaves []int) bool {
	r := len(q.red)
	points := append(slices.Clone(q.red), q.blue...)
	for s := 1; s < 1<<len(points); s++ {
		t := points[bits.TrailingZeros(uint(s))]
		n := 0
		for a := s; a != 0; a &= a - 1 {
			z := bits.TrailingZeros(uint(a))
			n += leaves[z]
			t = meet(t, points[z])
		}
		for x := range r {
			t[x]++
		}
		bound := above(g.blue, t)
		if bound < r && above(q.blue, t)+n > bound {
			return false
		}
	}
	return true
}

// Is there a single injection valid at all levels? No truncation here.
func injection(g, k profile) bool {
	matched := make([]int, len(g.blue))
	var augment func(int, []bool) bool
	augment = func(z int, seen []bool) bool {
		for y, v := range g.blue {
			if !seen[y] && covers(v, k.blue[z]) {
				seen[y] = true
				if matched[y] == 0 || augment(matched[y]-1, seen) {
					matched[y] = z + 1
					return true
				}
			}
		}
		return false
	}
	for z := range k.blue {
		if !augment(z, make([]bool, len(matched))) {
			return false
		}
	}
	return true
}
