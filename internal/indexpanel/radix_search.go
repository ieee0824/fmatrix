//go:build !armprobe || radixprobe

package indexpanel

// A bill compares lexicographically: objective first, corrected cells
// second. A saving can have a negative second component, even when the
// first component is positive. Keep both signed throughout the search.
type radixBill struct{ units, errors int }

var radixInfinity = radixBill{1 << 29, 0}

func (x radixBill) less(y radixBill) bool {
	return x.units < y.units || x.units == y.units && x.errors < y.errors
}
func (x radixBill) add(y radixBill) radixBill {
	return radixBill{x.units + y.units, x.errors + y.errors}
}
func (x radixBill) sub(y radixBill) radixBill {
	return radixBill{x.units - y.units, x.errors - y.errors}
}
func (x radixBill) extra(n int) radixBill { return radixBill{x.units + n, x.errors} }
func cheaperBill(x, y radixBill) radixBill {
	if x.less(y) {
		return x
	}
	return y
}

type radixVote struct{ literals, errors uint16 }

func (v radixVote) bill(price int) radixBill {
	return radixBill{int(v.literals) + price*int(v.errors), int(v.errors)}
}

type radixEdge struct {
	to, width int
	charge    radixBill
}
type radixNode struct {
	at, start, stop, offset int
	parent                  int // a larger divisor used to derive this node's prefix sums
	finish, split           radixBill
	unbroken, pivot         int
}
type radixChoice struct {
	cost  radixBill
	q, n  int
	edges [16]int
}

type radixGraph struct {
	m, k, price int
	nodes       []radixNode
	edges       []radixEdge
	votes       []radixVote
	tail        []radixBill
	cap         [128]radixBill
}

func radixNodes(m int) []radixNode {
	n := 0
	for d := 1; d*d <= m; d++ {
		if m%d == 0 {
			n++
			if d*d != m {
				n++
			}
		}
	}
	if n < 3 {
		return nil
	}
	nodes := make([]radixNode, 0, n)
	// Keep the order deterministic. A chain of proper divisors of m
	// can have at most 15 edges in this row domain.
	for d := 1; d <= m; d++ {
		if m%d == 0 {
			nodes = append(nodes, radixNode{at: d})
		}
	}
	return nodes
}

func newRadixGraph(m, k, price int) *radixGraph {
	g := &radixGraph{m: m, k: k, price: price, nodes: radixNodes(m)}
	last := len(g.nodes) - 1
	if last < 0 {
		return g
	}
	edges, offset := 0, 0
	for i := range g.nodes {
		u := &g.nodes[i]
		u.start, u.offset = edges, offset
		offset += u.at + 1
		for j := i + 1; j <= last; j++ {
			if g.nodes[j].at%u.at == 0 && !(i == 0 && j == last) {
				edges++
			}
		}
		u.stop = edges
	}
	g.edges = make([]radixEdge, edges)
	for i := range g.nodes {
		node := &g.nodes[i]
		z := node.start
		for j := i + 1; j <= last; j++ {
			v := g.nodes[j].at
			if v%node.at == 0 && !(i == 0 && j == last) {
				if z == node.start {
					node.parent = j
				}
				g.edges[z] = radixEdge{to: j, width: v / node.at}
				z++
			}
		}
	}
	g.votes = make([]radixVote, k*edges)
	g.tail = make([]radixBill, k*len(g.nodes))
	return g
}

// For a fixed column, P_v(t) counts ones in the first t positions of
// each aligned block of length v, summed over the blocks. Reuse a parent
// multiple of v. All values, including P_v(v), fit in uint16.
func (g *radixGraph) prices(x []int8) {
	last := len(g.nodes) - 1
	end := g.nodes[last].offset
	sum := make([]uint16, end+g.m+1)
	for col := range g.k {
		top := sum[end:]
		for t := range g.m {
			top[t+1] = top[t] + uint16(x[t*g.k+col])
		}
		w := int(top[g.m])
		b := radixBill{priceOfConstant(w, g.m, g.price), min(w, g.m-w)}
		g.cap[col] = b
		g.tail[last*g.k+col] = b
		for i := last - 1; i > 0; i-- {
			s := g.nodes[i]
			u := s.at
			v := g.nodes[s.parent]
			p := sum[s.offset : s.offset+u+1]
			from := sum[v.offset : v.offset+v.at+1]
			clear(p)
			for first := 0; first < v.at; first += u {
				block := from[first : first+u+1]
				for j := 1; j <= u; j++ {
					p[j] += block[j] - block[0]
				}
			}
		}
		for _, u := range g.nodes {
			for id := u.start; id < u.stop; id++ {
				e := g.edges[id]
				v := g.nodes[e.to]
				p := sum[v.offset : v.offset+v.at+1]
				h := g.m / e.width
				var errors, ones, zeros int
				for j := u.at; j <= v.at; j += u.at {
					count := int(p[j] - p[j-u.at])
					errors += min(count, h-count)
					if 2*count > h {
						ones++
					} else if 2*count < h {
						zeros++
					}
				}
				g.votes[id*g.k+col] = radixVote{uint16(min(ones, 1+zeros)), uint16(errors)}
			}
		}
	}
}

// cap[c] is at most the second-cheapest price on every complete path:
// two compatible edges can never both earn a positive discount for
// column c. The last node contributes the constant predictor.
func (g *radixGraph) bounds() radixBill {
	last := len(g.nodes) - 1
	for i := last - 1; i >= 0; i-- {
		u := g.nodes[i]
		for col := range g.k {
			best := radixInfinity
			for id := u.start; id < u.stop; id++ {
				v := g.votes[id*g.k+col].bill(g.price)
				w := g.tail[g.edges[id].to*g.k+col]
				best = cheaperBill(best, cheaperBill(v, w))
				if v.less(w) {
					v = w
				}
				g.cap[col] = cheaperBill(g.cap[col], v)
			}
			g.tail[i*g.k+col] = best
		}
	}
	base := radixBill{units: 4}
	for _, b := range g.cap[:g.k] {
		base = base.add(b)
	}
	g.nodes[last].split = radixInfinity
	for i := last - 1; i >= 0; i-- {
		n := &g.nodes[i]
		n.finish, n.split = radixInfinity, radixInfinity
		for id := n.start; id < n.stop; id++ {
			e := &g.edges[id]
			v := &g.nodes[e.to]
			bill := radixBill{units: 2 + e.width}
			for col, c := range g.cap[:g.k] {
				t := g.votes[id*g.k+col].bill(g.price)
				if t.less(c) {
					bill = bill.add(t.sub(c))
				}
			}
			e.charge = bill
			z := bill.add(v.finish)
			if z.less(n.finish) {
				n.finish, n.unbroken = z, id
			}
			next := v.split
			if e.to != last {
				next = cheaperBill(next, v.finish.extra(g.scratch(v.at)))
			}
			if z = bill.add(next); z.less(n.split) {
				n.split, n.pivot = z, id
			}
		}
	}
	return base
}

func (g *radixGraph) scratch(q int) int {
	if q == 0 {
		return 1 << 28
	}
	return 8 * (g.m/q + q)
}

type radixWalk struct {
	best, path radixChoice
	prefix     []radixBill
	prune      bool
}

// The capped part is additive even when many columns prefer the same
// digit. For each column separately, restore a lower bound on the
// uncapped remainder using its best attainable suffix. At the terminal
// node this bound is exact. Exhaustive mode scores leaves independently.
func (g *radixGraph) visit(w *radixWalk, i, q, depth int, paid radixBill) {
	n := g.nodes[i]
	k := g.k
	prefix := w.prefix[depth*k : (depth+1)*k]
	rank := n.pivot
	floor := n.split
	if settled := n.finish.extra(g.scratch(q)); settled.less(floor) {
		floor, rank = settled, n.unbroken
	}
	atEnd := i == len(g.nodes)-1
	if w.prune {
		floor = floor.add(paid)
		for col, b := range prefix {
			v := cheaperBill(b, g.tail[i*k+col])
			if c := g.cap[col]; c.less(v) {
				floor = floor.add(v.sub(c))
			}
		}
		if w.best.cost.less(floor) || w.best.q == 0 && floor.units >= w.best.cost.units {
			return
		}
	}
	if atEnd {
		if !w.prune {
			floor = radixBill{units: 4 + g.scratch(q)}
			for _, id := range w.path.edges[:depth] {
				floor.units += 2 + g.edges[id].width
			}
			for _, v := range prefix {
				floor = floor.add(v)
			}
		}
		if floor.less(w.best.cost) || floor == w.best.cost && q < w.best.q {
			w.best = radixChoice{cost: floor, q: q, n: depth, edges: w.path.edges}
		}
		return
	}
	// Visit a path favored by the lower bound first to get an incumbent.
	for z := n.start - 1; z < n.stop; z++ {
		id := z
		if z == n.start-1 {
			id = rank
		} else if z == rank {
			continue
		}
		e := g.edges[id]
		child := w.prefix[(depth+1)*k : (depth+2)*k]
		for j, b := range prefix {
			child[j] = cheaperBill(b, g.votes[id*k+j].bill(g.price))
		}
		r, t := q, g.nodes[e.to].at
		if t != g.m {
			a, b := g.scratch(t), g.scratch(q)
			if a < b || a == b && t < q {
				r = t
			}
		}
		w.path.edges[depth] = id
		g.visit(w, e.to, r, depth+1, paid.add(e.charge))
	}
}

func (g *radixGraph) solve(x []int8, limit int, prune bool) radixChoice {
	if len(g.nodes) == 0 {
		return radixChoice{cost: radixBill{units: limit}}
	}
	g.prices(x)
	return g.quoted(limit, prune)
}

func (g *radixGraph) quoted(limit int, prune bool) radixChoice {
	base := g.bounds()
	w := radixWalk{best: radixChoice{cost: radixBill{units: limit}}, prefix: make([]radixBill, 16*g.k), prune: prune}
	for i := range g.k {
		w.prefix[i] = radixInfinity
	}
	g.visit(&w, 0, 0, 0, base)
	return w.best
}
