//go:build chainbench || armprobe

package blockdot

// PackRowRoute4 objectives. The unrestricted tree is chosen among the
// edges within radius and direct edges to zero. A free-order tree uses
// an explicit traversal. Monotone alternatives use four-bit lags.
const (
	RowRouteBytes = iota
	RowRouteHamming
	RowRouteStar
	RowRouteLocal // only the two implicit orders, compare packed sizes
)

const (
	routeUp = iota
	routeDown
	routeTree
)

// Each vertex keeps three best incident edges, never the whole graph.
// The key for a tree edge is the price of its data, ignoring routing.
type routeEdge struct{ words, pairs, parent uint16 }
type routeVertex struct {
	key, past, future routeEdge
	where             int32
}

type routeSearch struct {
	nodes   []routeVertex
	heap    []uint16
	byPairs bool
}

func (s *routeSearch) less(a, b routeEdge) bool {
	if s.byPairs && a.pairs != b.pairs {
		return a.pairs < b.pairs
	}
	if a.words != b.words {
		return a.words < b.words
	}
	if a.pairs != b.pairs {
		return a.pairs < b.pairs
	}
	return a.parent < b.parent // prefer the direct edge on ties
}

func (s *routeSearch) above(i, j int) bool {
	x, y := s.heap[i], s.heap[j]
	a, b := s.nodes[x].key, s.nodes[y].key
	if a == b {
		return x < y
	}
	return s.less(a, b)
}

func (s *routeSearch) swap(i, j int) {
	x, y := s.heap[i], s.heap[j]
	s.heap[i], s.heap[j] = y, x
	s.nodes[x].where, s.nodes[y].where = int32(j), int32(i)
}

func (s *routeSearch) sink(i int) {
	for {
		j := 2*i + 1
		if j >= len(s.heap) {
			return
		}
		if j+1 < len(s.heap) && s.above(j+1, j) {
			j++
		}
		if !s.above(j, i) {
			return
		}
		s.swap(i, j)
		i = j
	}
}

func (s *routeSearch) pop() int {
	n := len(s.heap) - 1
	i := int(s.heap[0])
	s.swap(0, n)
	s.heap = s.heap[:n]
	s.nodes[i].where = -1
	s.sink(0)
	return i
}

func (s *routeSearch) improve(e *routeEdge, v routeEdge) {
	if s.less(v, *e) {
		*e = v
	}
}

type routePrice struct{ words, pairs, links int }

func (q *routePrice) add(x routeEdge) {
	q.words += int(x.words)
	q.pairs += int(x.pairs)
	if x.parent != 0 {
		q.links++
	}
}

func (s *routeSearch) better(x, y routePrice) bool {
	if s.byPairs && x.pairs != y.pairs {
		return x.pairs < y.pairs
	}
	if x.words != y.words {
		return x.words < y.words
	}
	if x.pairs != y.pairs {
		return x.pairs < y.pairs
	}
	return x.links < y.links
}

// A slab of at most 8192 columns. Parent code zero is the virtual
// root. Vertices in the temporary plan are otherwise numbered 1..m.
type routeSlab struct {
	src           []int8
	k, start, end int
}

func (p routeSlab) row(i int) []int8 {
	if i < 0 {
		return nil
	}
	return p.src[i*p.k+p.start : i*p.k+p.end]
}

func routeCompare(a, b []int8) routeEdge {
	q := routeMeasure(a, b)
	return routeEdge{words: uint16(q.words()), pairs: uint16(q.pairs())}
}

// Evaluate the direct edge of every vertex once and each undirected
// neighbor pair once when the first endpoint leaves the heap. That one
// measurement updates both possible monotone orders and Prim's key.
func (s *routeSearch) choose(order []uint32, p routeSlab, r int, allowTree bool) (mode int, cost, tree routePrice) {
	m := len(order)
	s.heap = s.heap[:m]
	for i := range m {
		e := routeCompare(p.row(i), nil)
		s.nodes[i] = routeVertex{key: e, past: e, future: e, where: int32(i)}
		s.heap[i] = uint16(i)
	}
	for i := m/2 - 1; i >= 0; i-- {
		s.sink(i)
	}
	for t := range m {
		i := s.pop()
		u := &s.nodes[i]
		order[t] = uint32(i)<<16 | uint32(u.key.parent)
		tree.add(u.key)
		row := p.row(i)
		for j := max(0, i-r); j <= min(m-1, i+r); j++ {
			v := &s.nodes[j]
			if v.where < 0 {
				continue
			}
			e := routeCompare(row, p.row(j))
			ei, ej := e, e
			ei.parent, ej.parent = uint16(i+1), uint16(j+1)
			if i < j {
				s.improve(&u.future, ej)
				s.improve(&v.past, ei)
			} else {
				s.improve(&u.past, ej)
				s.improve(&v.future, ei)
			}
			if s.less(ei, v.key) {
				v.key = ei
				for a := int(v.where); a > 0 && s.above(a, (a-1)/2); a = (a - 1) / 2 {
					s.swap(a, (a-1)/2)
				}
			}
		}
	}
	var reverse routePrice
	for i := range s.nodes {
		cost.add(s.nodes[i].past)
		reverse.add(s.nodes[i].future)
	}
	if s.better(reverse, cost) {
		mode, cost = routeDown, reverse
	}
	explicit := tree
	explicit.words += m // child and parent ids
	if allowTree && s.better(explicit, cost) {
		return routeTree, explicit, tree
	}
	for t := range m {
		i := t
		if mode == routeDown {
			i = m - 1 - t
		}
		e := s.nodes[i].past
		if mode == routeDown {
			e = s.nodes[i].future
		}
		order[t] = uint32(i)<<16 | uint32(e.parent)
	}
	return
}
