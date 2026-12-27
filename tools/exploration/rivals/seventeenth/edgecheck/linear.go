// Independent verifier for the allocation problem in one/NEXT section 7.
// It tests the sufficient local hypotheses only, not a converse about D.
package main

import "math/bits"

type link struct{ a, b int }
type vertex struct{ red, leaves int }

func (v vertex) need(a, received, j int) bool {
	if a == 0 && v.red == 2 && v.leaves == 0 {
		return true
	} // excluded red pair
	cost := max(0, min(j, a-1)-v.leaves)
	return received-cost >= max(0, 3+v.leaves-v.red)
}

// Bits 2..3: received by this endpoint. Bit 1: this endpoint receives
// something on another edge. Bit 0: the opposite endpoint does likewise.
func flip(s int) int {
	return (2-(s>>2))*4 + (s&1)*2 + ((s >> 1) & 1)
}

// One mask per incident edge. A parent edge and non-tree edges are
// fixed to one state each. The child masks are independent choices.
func local(v vertex, masks []uint16) bool {
	// If at least three units arrive, all self flags must be true.
	// Increasing the receipt on one edge by one can increase the cost
	// by at most one. Maximize receipt, minimizing j for equal receipts.
	b, j := 0, 0
	for _, mask := range masks {
		allowed := mask & 0x0ccc
		if allowed == 0 {
			b = -1
			break
		}
		s := bits.Len16(allowed) - 1
		b += s >> 2
		j += 1 - (s & 1)
	}
	if b >= 3 && v.need(len(masks), b, j) {
		return true
	}

	// For the remaining totals only the smallest j for each partial
	// receipt 0, 1, 2 is relevant. Fix the target total before checking
	// the self flag. An unreachable value exceeds any realizable j.
	inf := len(masks) + 1
	for target := 0; target <= 2; target++ {
		best := [3]int{0, inf, inf}
		for _, mask := range masks {
			next := [3]int{inf, inf, inf}
			for ; mask != 0; mask &= mask - 1 {
				s := bits.TrailingZeros16(mask)
				h := s >> 2
				if (target > h) != (s&2 != 0) {
					continue
				}
				extra := 1 - (s & 1)
				for seen := 0; seen+h <= target; seen++ {
					next[seen+h] = min(next[seen+h], best[seen]+extra)
				}
			}
			best = next
		}
		if best[target] < inf && v.need(len(masks), target, best[target]) {
			return true
		}
	}
	return false
}

type treeArc struct{ child, port int }
type chord struct{ a, b, portA, portB int }
type forest struct {
	order, degree []int
	children      [][]treeArc
	chords        []chord
	masks         [][]uint16
	hasParent     []bool
}

// Use one spanning forest. Each tree edge appears as a port at the child
// (index zero) and a separate port in the parent. For a chord both ports
// are fixed by the same enumerated state, viewed from opposite ends.
func build(n int, edges []link) *forest {
	f := &forest{
		degree: make([]int, n), children: make([][]treeArc, n),
		masks: make([][]uint16, n), hasParent: make([]bool, n),
	}
	adj := make([][]int, n)
	for i, e := range edges {
		adj[e.a] = append(adj[e.a], i)
		adj[e.b] = append(adj[e.b], i)
		f.degree[e.a]++
		f.degree[e.b]++
	}
	seen := make([]bool, n)
	used := make([]bool, len(edges))
	port := func(v int) int {
		n := len(f.masks[v])
		f.masks[v] = append(f.masks[v], 0)
		return n
	}
	for r := range n {
		if seen[r] {
			continue
		}
		seen[r] = true
		start := len(f.order)
		f.order = append(f.order, r)
		for p := start; p < len(f.order); p++ {
			v := f.order[p]
			for _, id := range adj[v] {
				if used[id] {
					continue
				}
				used[id] = true
				e := edges[id]
				w := e.a + e.b - v
				if !seen[w] {
					seen[w] = true
					f.hasParent[w] = true
					f.order = append(f.order, w)
					if port(w) != 0 {
						panic("parent")
					}
					f.children[v] = append(f.children[v], treeArc{w, port(v)})
				} else {
					f.chords = append(f.chords, chord{v, w, port(v), port(w)})
				}
			}
		}
	}
	return f
}

func (f *forest) solve(nodes []vertex) bool {
	var set func(int) bool
	set = func(i int) bool {
		if i < len(f.chords) {
			e := f.chords[i]
			for s := range 12 {
				f.masks[e.a][e.portA] = 1 << s
				f.masks[e.b][e.portB] = 1 << flip(s)
				if set(i + 1) {
					return true
				}
			}
			return false
		}
		for p := len(f.order) - 1; p >= 0; p-- {
			v := f.order[p]
			for _, e := range f.children[v] {
				mask := uint16(0)
				for s := range 12 {
					f.masks[e.child][0] = 1 << s
					if local(nodes[e.child], f.masks[e.child]) {
						mask |= 1 << flip(s)
					}
				}
				if mask == 0 {
					return false
				}
				f.masks[v][e.port] = mask
			}
			if !f.hasParent[v] && !local(nodes[v], f.masks[v]) {
				return false
			}
		}
		return true
	}
	return set(0)
}
