package rowsum

import "math/rand/v2"

// A vertex indexed by its current neighbourhood can be dropped as
// soon as it is equal to another vertex on the same side. An adjacency
// change unlinks the old index entry and queues the vertex exactly once.
type vertex struct {
	salt, key  uint64
	head, deg  uint32
	next, mark uint32
	indexed    bool
}
type arc struct{ to, next, prev uint32 }
type graph struct {
	v     []vertex
	arcs  []arc // pairs of opposite arcs, starting at 2
	q     []uint32
	index map[uint64]uint32 // 1 + vertex index, collision list
}

func (g *graph) insert(x, y uint32) {
	a := &g.v[x]
	link := uint32(len(g.arcs))
	if a.head != 0 {
		g.arcs[a.head].prev = link
	}
	g.arcs = append(g.arcs, arc{to: y, next: a.head})
	a.key ^= g.v[y].salt
	a.head = link
	a.deg++
}

func incidence(a relation) graph {
	n := a.rows + a.cols
	g := graph{v: make([]vertex, n), arcs: make([]arc, 2, 2+2*len(a.edges)),
		q: make([]uint32, n), index: make(map[uint64]uint32)}
	for i := range n {
		g.v[i].salt = rand.Uint64()
		g.q[i] = uint32(i)
	}
	for _, e := range a.edges {
		r, x := uint32(e.row), uint32(a.rows+e.col)
		g.insert(r, x)
		g.insert(x, r)
	}
	return g
}

// Salts are only a filter. Check the complete sets on every hash
// match, even with identical salts.
func (g *graph) equal(x, y uint32) bool {
	if g.v[x].deg != g.v[y].deg {
		return false
	}
	for e := g.v[x].head; e != 0; e = g.arcs[e].next {
		g.v[g.arcs[e].to].mark = x + 1
	}
	ok := true
	for e := g.v[y].head; e != 0; e = g.arcs[e].next {
		if g.v[g.arcs[e].to].mark != x+1 {
			ok = false
			break
		}
	}
	for e := g.v[x].head; e != 0; e = g.arcs[e].next {
		g.v[g.arcs[e].to].mark = 0
	}
	return ok
}
func (g *graph) findOrRegister(x uint32) (uint32, bool) {
	a := &g.v[x]
	first := g.index[a.key]
	for b := first; b != 0; b = g.v[b-1].next {
		if g.equal(x, b-1) {
			return b - 1, true
		}
	}
	a.indexed = true
	a.next = first
	g.index[a.key] = x + 1
	return 0, false
}

func (g *graph) requeue(x uint32) {
	a := &g.v[x]
	if !a.indexed {
		return
	} // already queued
	b := g.index[a.key]
	if b == x+1 {
		if a.next == 0 {
			delete(g.index, a.key)
		} else {
			g.index[a.key] = a.next
		}
	} else {
		for g.v[b-1].next != x+1 {
			b = g.v[b-1].next
		}
		g.v[b-1].next = a.next
	}
	a.indexed = false
	g.q = append(g.q, x)
}

func (g *graph) erase(x uint32) {
	a := &g.v[x]
	for e := a.head; e != 0; e = g.arcs[e].next {
		y := g.arcs[e].to
		g.requeue(y)
		b := &g.v[y]
		z := g.arcs[e^1]
		if z.prev == 0 {
			b.head = z.next
		} else {
			g.arcs[z.prev].next = z.next
		}
		if z.next != 0 {
			g.arcs[z.next].prev = z.prev
		}
		b.deg--
		b.key ^= a.salt
	}
	a.head, a.deg = 0, 0
}

// A pending write either aliases the answer for another row, or
// restores an atom that was needed only here at deletion time.
type pending struct {
	row, source int
	atom        id
}

// All these operations preserve the exact optimum up to the charged
// number of gates. Names must be captured before any later twin merge.
func (g *graph) peel(c *circuit, names []id, s *Stats) []pending {
	m := len(c.out)
	var undo []pending
	for len(g.q) > 0 {
		i := len(g.q) - 1
		x := g.q[i]
		g.q = g.q[:i]
		a := &g.v[x]
		switch a.deg {
		case 0:
			continue
		case 1:
			y := int(g.arcs[a.head].to)
			if int(x) < m {
				c.out[x] = names[y-m]
			} else if g.v[y].deg == 1 {
				c.out[y] = names[int(x)-m]
			} else {
				undo = append(undo, pending{row: y, atom: names[int(x)-m]})
				c.lower++
				s.Private++
			}
		default:
			y, found := g.findOrRegister(x)
			if !found {
				continue
			}
			if int(x) < m {
				undo = append(undo, pending{row: int(x), source: int(y)})
				s.DuplicateRows++
			} else {
				j := int(y) - m
				names[j] = c.add(names[j], names[int(x)-m])
				c.lower++
				s.DuplicateAtoms++
			}
		}
		g.erase(x)
	}
	return undo
}

func restore(c *circuit, undo []pending) {
	for j := len(undo) - 1; j >= 0; j-- {
		t := undo[j]
		if t.atom != 0 {
			c.out[t.row] = c.add(c.out[t.row], t.atom)
		} else {
			c.out[t.row] = c.out[t.source]
		}
	}
}
