//go:build !armprobe

package arbor

import (
	"container/heap"
	"errors"
	"math/bits"
)

// Each bit is one row. For a Fitch state the two planes force one and
// zero respectively. For an occurrence set they mean add and subtract.
type planes struct{ p, n []uint64 }

func arena(count, words int) []planes {
	x := make([]planes, count)
	slab := make([]uint64, count*2*words)
	take := func() []uint64 { q := slab[:words:words]; slab = slab[words:]; return q }
	for i := range x {
		x[i] = planes{take(), take()}
	}
	return x
}

func pop(x []uint64) int {
	n := 0
	for _, v := range x {
		n += bits.OnesCount64(v)
	}
	return n
}

func dist(x, y []uint64) int {
	n := 0
	for j, v := range x {
		n += bits.OnesCount64(v ^ y[j])
	}
	return n
}

func combine(z, x, y planes) int {
	gain := 0
	for j, a := range x.p {
		b, c, d := x.n[j], y.p[j], y.n[j]
		gain += bits.OnesCount64(a & c)
		z.p[j], z.n[j] = (a&^d)|(c&^b), (b&^c)|(d&^a)
	}
	return gain
}

type edge struct{ x, y int }
type search struct {
	k, m             int
	nodes            []edge
	state, out, uses []planes
	gain             []int
	root             int
}

func (s *search) prim() {
	k := s.k
	child := make([][]int, k+1)
	key, parent := make([]int, k), make([]int, k)
	for i := range k {
		key[i], parent[i] = pop(s.state[i].p), k
	}
	for range k {
		v := -1
		for i, d := range key {
			if d >= 0 && (v < 0 || d < key[v] || d == key[v] && parent[i] < parent[v]) {
				v = i
			}
		}
		key[v] = -1
		p := parent[v]
		child[p] = append(child[p], v)
		for i := range k {
			if key[i] < 0 {
				continue
			}
			d := dist(s.state[i].p, s.state[v].p)
			if d < key[i] || d == key[i] && v < parent[i] {
				key[i], parent[i] = d, v
			}
		}
	}
	// Refine a vertex of degree >3 by a stable left fold in Prim order.
	var visit func(int) int
	visit = func(v int) int {
		node := v
		if v == k {
			node = -1
		}
		for _, j := range child[v] {
			t := visit(j)
			if node < 0 {
				node = t
				continue
			}
			s.nodes = append(s.nodes, edge{node, t})
			node = len(s.nodes) - 1
		}
		return node
	}
	s.root = visit(k)
}

func (s *search) fill(v int) {
	if v < s.k {
		return
	}
	t := s.nodes[v]
	s.fill(t.x)
	s.fill(t.y)
	s.gain[v] = combine(s.state[v], s.state[t.x], s.state[t.y])
}

// Only resolved 2+2 splits of the four adjacent subtrees change score.
func quartet(x, y, z, w planes) int {
	n := 0
	for i, v := range x.p {
		n += bits.OnesCount64((v & y.p[i] & z.n[i] & w.n[i]) | (x.n[i] & y.n[i] & z.p[i] & w.p[i]))
	}
	return n
}

func (s *search) improve() int {
	upper := s.out[s.root]
	for i, v := range s.state[0].p {
		upper.n[i] = v | s.state[0].n[i]
	}
	for step := 0; ; step++ {
		s.fill(s.root)
		if step == s.k {
			return step
		}
		best, at, child := 0, 0, 0
		var a, b edge
		var visit func(int)
		visit = func(v int) {
			t := s.nodes[v]
			for _, leg := range [...]edge{t, {t.y, t.x}} {
				left, right := leg.x, leg.y
				if left < s.k {
					continue
				}
				part := s.nodes[left]
				peer, above := s.state[right], s.out[v]
				old := quartet(s.state[part.x], s.state[part.y], peer, above)
				for _, q := range [...]edge{part, {part.y, part.x}} {
					delta := quartet(s.state[q.x], peer, s.state[q.y], above) - old
					if delta > best {
						best, at, child = delta, v, left
						a, b = edge{left, q.y}, edge{q.x, right}
					}
				}
				combine(s.out[left], above, peer)
				visit(left)
			}
		}
		visit(s.root)
		if best == 0 {
			return step
		}
		s.nodes[at], s.nodes[child] = a, b
	}
}

// Full is the reward when keeping this entire subtree. Best allows a
// cut at this node, in which case the two children optimize independently.
func (s *search) prune(v, price int, keep []bool) (full, best int) {
	if v < s.k {
		return 0, 0
	}
	e := s.nodes[v]
	a, b := s.prune(e.x, price, keep)
	c, d := s.prune(e.y, price, keep)
	full = a + c + s.gain[v] - price
	keep[v] = full > b+d
	return full, max(full, b+d)
}

func (r *Recipe) add(x, y int) {
	j := Header + 2*r.Count()
	r[j], r[j+1] = byte(x), byte(y)
	r[0]++
}

// Send the parent state down the tree. At a tie the child inherits it,
// so its row needs no term on this edge.
func (s *search) forest(r *Recipe, keep []bool) {
	var encode func(int, []uint64) int
	encode = func(v int, parent []uint64) int {
		u := s.state[v]
		value := s.out[v].p
		for j, a := range u.p {
			value[j] = a | (parent[j] &^ u.n[j])
		}
		id := v
		if v >= s.k {
			e := s.nodes[v]
			x := encode(e.x, value)
			y := encode(e.y, value)
			id = s.k + r.Count()
			r.add(min(x, y), max(x, y))
		}
		w := s.uses[id]
		for j, x := range value {
			w.p[j] = x &^ parent[j]
			w.n[j] = parent[j] &^ x
		}
		return id
	}
	zero := make([]uint64, len(s.state[0].p))
	var visit func(int)
	visit = func(v int) {
		if v < s.k || keep == nil || keep[v] {
			encode(v, zero)
			return
		}
		e := s.nodes[v]
		visit(e.x)
		visit(e.y)
	}
	visit(s.root)
	r[1] = r[0]
}

type offer struct {
	value, x, y int
	sub         bool
}
type agenda []offer

func (a agenda) Len() int      { return len(a) }
func (a agenda) Swap(i, j int) { a[i], a[j] = a[j], a[i] }
func (a agenda) Less(i, j int) bool {
	x, y := a[i], a[j]
	if x.value != y.value {
		return x.value > y.value
	}
	if x.x != y.x {
		return x.x < y.x
	}
	if x.y != y.y {
		return x.y < y.y
	}
	return !x.sub && y.sub
}
func (a *agenda) Push(v any) { *a = append(*a, v.(offer)) }
func (a *agenda) Pop() any {
	j := len(*a) - 1
	v := (*a)[j]
	*a = (*a)[:j]
	return v
}

func share(x, y planes, sub bool) int {
	if sub {
		y.p, y.n = y.n, y.p
	}
	n := 0
	for j, p := range x.p {
		n += bits.OnesCount64((p & y.p[j]) | (x.n[j] & y.n[j]))
	}
	return n
}

func (s *search) pairs(r *Recipe, signed bool) (saved int) {
	// A stale candidate is an upper bound: old terms only lose uses.
	q := make(agenda, 0, s.k*s.k)
	put := func(i, j int, sub bool) {
		n := share(s.uses[i], s.uses[j], sub)
		if n > 10 {
			heap.Push(&q, offer{n, i, j, sub})
		}
	}
	add := func(j int) {
		for i := range j {
			put(i, j, false)
			if signed {
				put(i, j, true)
			}
		}
	}
	if r.Count() == s.k-1 {
		return
	}
	for j := range s.k + r.Count() {
		add(j)
	}
	for len(q) > 0 && r.Count() < s.k-1 {
		a := heap.Pop(&q).(offer)
		x, y := s.uses[a.x], s.uses[a.y]
		n := share(x, y, a.sub)
		if n != a.value {
			if n > 10 {
				a.value = n
				heap.Push(&q, a)
			}
			continue
		}
		saved += n
		if a.sub {
			y.p, y.n = y.n, y.p
			r.add(a.y, a.x)
		} else {
			r.add(a.x, a.y)
		}
		id := s.k + r.Count() - 1
		v := s.uses[id]
		for j, p := range x.p {
			plus, minus := p&y.p[j], x.n[j]&y.n[j]
			v.p[j], v.n[j] = plus, minus
			mask := plus | minus
			x.p[j] &^= mask
			x.n[j] &^= mask
			y.p[j] &^= mask
			y.n[j] &^= mask
		}
		if r.Count() < s.k-1 {
			add(id)
		}
	}
	return saved
}

// Design fixes all routes without consulting B. Tie breaking is part
// of the offline protocol so the independent planner can check every byte.
func Design(a []int8, m, k int) (Bundle, error) {
	return design(a, m, k, 1<<Choices-1, nil)
}

// DesignOne computes a single recipe without running the other searches.
// For each kind the exact result must agree with Design, including ties.
func DesignOne(a []int8, m, k, kind int) (Recipe, error) {
	if kind < 0 || kind >= Choices {
		return Recipe{}, errors.New("arbor: invalid recipe kind")
	}
	b, e := design(a, m, k, 1<<kind, nil)
	return b[kind], e
}

// DesignSized returns the centered recipe and the exact residual count
// on its training input. Each accepted merge removes one item on every
// row to which it applies. No second pass over A or per-row metadata
// is required. A different input may need more or fewer items.
func DesignSized(a []int8, m, k int) (Recipe, int, error) {
	var count int
	b, e := design(a, m, k, 1<<Center, &count)
	return b[Center], count, e
}

func design(a []int8, m, k, mask int, count *int) (out Bundle, err error) {
	if k < 1 || k > MaxK || m <= 0 || m > len(a)/k || len(a) != m*k {
		return out, errors.New("arbor: invalid dimensions")
	}
	chunks := (m-1)/64 + 1
	n := 2*k - 1
	trees := mask&(1<<Tree|1<<Hybrid) != 0
	size := k
	if trees {
		size = n
	}
	s := &search{k: k, m: m, state: arena(size, chunks), uses: arena(n, chunks)}
	for i := range m {
		for j, x := range a[i*k : i*k+k] {
			v := s.state[j]
			if x == 1 {
				v.p[i>>6] |= 1 << (i & 63)
			} else if x == 0 {
				v.n[i>>6] |= 1 << (i & 63)
			} else {
				return out, errors.New("arbor: not binary")
			}
		}
	}
	for _, id := range []int{Positive, Center} {
		if mask&(1<<id) == 0 {
			continue
		}
		terms := 0
		for j := range k {
			src := s.state[j].p
			if id == Center {
				n := pop(src)
				if n > m/2 {
					src = s.state[j].n
					out[id][2+j/8] |= 1 << (j & 7)
					n = m - n
				}
				terms += n
			}
			copy(s.uses[j].p, src)
			clear(s.uses[j].n)
		}
		saved := s.pairs(&out[id], false)
		if count != nil && id == Center {
			*count = terms - saved
		}
	}
	if !trees {
		return out, nil
	}
	s.nodes = make([]edge, k, n)
	s.gain = make([]int, n)
	s.out = arena(n, chunks)
	s.prim()
	s.improve()
	if mask&(1<<Tree) != 0 {
		s.forest(&out[Tree], nil)
	}
	if mask&(1<<Hybrid) == 0 {
		return out, nil
	}
	keep := make([]bool, n)
	s.prune(s.root, m/40, keep)
	s.forest(&out[Hybrid], keep)
	s.pairs(&out[Hybrid], true)
	return out, nil
}
