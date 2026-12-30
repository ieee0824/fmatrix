package factorgrid

import "unsafe"

// MergeFlow is a fixed integer matrix. Its leaves and binary expressions
// identify row restrictions up to sign. Missing children cost no wire.
// Plans own their data; one may share a plan across independent workers.
type MergeFlow struct {
	m, d, depth    int
	products, only int32
	through        []int32
	col            []int32
	coef           []int64
	pairs          []flowPair
	routes         []flowRoute
	to             []int32
	sinks          []flowSink
	rows           []int32
}

// All wires use one-based indices. Only the second operand can be negative.
type flowPair struct{ a, b int32 }
type flowRoute struct {
	end, level                        int32
	sink, guard, positive, live, only bool
}

// Physical rows [previous end, mid) and [mid,end) need +src and -src.
type flowSink struct{ src, mid, end int32 }

func (p *MergeFlow) Rows() int { return p.m }
func (p *MergeFlow) Cols() int { return p.d }

type MergeFlowLayout struct {
	Leaves, Products, Pairs, Depth             int
	Outputs, Negations, Guards, PositiveGuards int
}

// Layout counts gates before input-dependent pruning. Outputs counts
// nonzero output expressions up to sign, not physical rows.
func (p *MergeFlow) Layout() MergeFlowLayout {
	s := MergeFlowLayout{Leaves: len(p.coef), Pairs: len(p.pairs), Depth: p.depth}
	for _, c := range p.coef {
		if c != 1 {
			s.Products++
		}
	}
	for _, e := range p.sinks {
		if e.src != 0 {
			s.Outputs++
		}
		if e.mid != e.end {
			s.Negations++
		}
	}
	for _, r := range p.routes {
		if r.guard {
			s.Guards++
		}
		if r.positive {
			s.PositiveGuards++
		}
	}
	return s
}

func (p *MergeFlow) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 4*(uint64(cap(p.through))+uint64(cap(p.col))+uint64(cap(p.rows))+uint64(cap(p.to))) +
		8*uint64(cap(p.coef)) + uint64(unsafe.Sizeof(flowPair{}))*uint64(cap(p.pairs)) +
		uint64(unsafe.Sizeof(flowRoute{}))*uint64(cap(p.routes)) + uint64(unsafe.Sizeof(flowSink{}))*uint64(cap(p.sinks))
}

func flowAbs(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}
func flowScalar(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

// CompileMergeFlow compiles a dense row-major m by d matrix in O(m*d)
// time. The two fixed shapes are MergeBalanced and MergePrefix.
func CompileMergeFlow(a []int64, m, d int, mode MergeMode) (*MergeFlow, error) {
	if !twoSideShape(m, d) || len(a) != m*d || (mode != MergeBalanced && mode != MergePrefix) {
		return nil, ErrShape
	}
	var entries []mergeEntry
	for i, x := range a {
		if x != 0 {
			entries = append(entries, mergeEntry{i % d, i / d, x})
		}
	}
	return compileFlow(entries, m, d, mode)
}

// CompileMergeFlowSparse takes nonzero entries in any order. Coordinates
// must be distinct. Time and space are O(m+d+len(terms)).
func CompileMergeFlowSparse(terms []MergeTerm, m, d int, mode MergeMode) (*MergeFlow, error) {
	if min(m, d) < 1 || max(m, d, len(terms)) > twoSideLimit || (mode != MergeBalanced && mode != MergePrefix) {
		return nil, ErrShape
	}
	entries, err := mergeTerms(terms, m, d, false)
	if err != nil {
		return nil, err
	}
	return compileFlow(entries, m, d, mode)
}

func compileFlow(e []mergeEntry, m, d int, mode MergeMode) (*MergeFlow, error) {
	order, err := mergeEntryOrder(e)
	if err != nil {
		return nil, err
	}
	rank, depth, err := sparseDepth(d, m, e, MergeOptions{Mode: mode})
	if err != nil {
		return nil, err
	}
	return emitFlow(e, m, d, order, rank, depth, nil), nil
}

// The optional depth list preserves the original branch of a pair,
// even if individual rows skip structurally empty subtrees.
func emitFlow(e []mergeEntry, m, d int, order, rank []int, depth mergeMax, heights *[]int32) *MergeFlow {
	joins, heads, roots := sparseForks(m, e, order, rank, depth)
	p := &MergeFlow{m: m, d: d, col: make([]int32, d+1)}
	wire := make([]int32, len(e)+len(joins))
	// self means that the expression equals its own negative mod 2^64.
	self := []bool{true}
	sorted := linearOrder(len(e), func(i int) uint64 { return uint64(flowScalar(e[i].value)) })
	byCol := linearOrder(len(e), func(i int) uint64 { return uint64(e[sorted[i]].leaf) })
	var last int64
	k := -1
	for _, u := range byCol {
		i := sorted[u]
		v := e[i]
		c := flowScalar(v.value)
		if k != v.leaf || c != last {
			k, last = v.leaf, c
			p.col[k+1]++
			p.coef = append(p.coef, c)
			self = append(self, c == -c)
		}
		id := int32(len(p.coef))
		if v.value != c {
			id = -id
		}
		wire[i] = id
	}
	for i := range d {
		p.col[i+1] += p.col[i]
	}
	// Each fork gets a canonical signed pair. Disjoint nonempty supports
	// prevent collisions between distinct intervals of the same depth.
	var group []int
	for h := len(heads) - 1; h >= 0; h-- {
		group = group[:0]
		for j := heads[h]; j != 0; j = joins[j-1].next {
			group = append(group, j-1)
		}
		if len(group) == 0 {
			continue
		}
		key := func(u int) uint64 {
			j := joins[group[u]]
			a, b, _ := flowCanonical(wire[j.left], wire[j.right], self)
			return uint64(a)<<32 | uint64(uint32(b))
		}
		var prev flowPair
		for _, u := range linearOrder(len(group), key) {
			i := group[u]
			j := joins[i]
			a, b, neg := flowCanonical(wire[j.left], wire[j.right], self)
			pair := flowPair{a, b}
			if pair != prev {
				prev = pair
				p.pairs = append(p.pairs, pair)
				if heights != nil {
					*heights = append(*heights, int32(h))
				}
				self = append(self, self[a] && self[flowAbs(b)])
			}
			id := int32(len(self) - 1)
			if neg {
				id = -id
			}
			wire[len(e)+i] = id
		}
	}
	p.routes = make([]flowRoute, len(self))
	p.makeSinks(roots, wire)
	p.connect()
	return p
}

// Self-negative subexpressions place no constraint on global orientation.
// Canonicalize using the leftmost non-self-negative operand.
func flowCanonical(a, b int32, self []bool) (int32, int32, bool) {
	x, y := flowAbs(a), flowAbs(b)
	if self[x] {
		return x, y, b < 0 && !self[y]
	}
	if a < 0 {
		b = -b
	}
	if self[y] {
		b = y
	}
	return x, b, a < 0
}

func (p *MergeFlow) makeSinks(roots []int, wire []int32) {
	key := func(i int) uint64 {
		j := roots[i]
		if j < 0 {
			return 0
		}
		s := wire[j]
		if s < 0 {
			return 2*uint64(-s) + 1
		}
		return 2 * uint64(s)
	}
	p.rows = make([]int32, p.m)
	var row flowSink
	for idx, i := range linearOrder(p.m, key) {
		k := key(i)
		id := int32(k >> 1)
		if id != row.src {
			if idx != 0 {
				p.sinks = append(p.sinks, row)
			}
			row = flowSink{id, int32(idx), int32(idx)}
		}
		p.rows[idx] = int32(i)
		row.end++
		if k&1 == 0 {
			row.mid++
		}
		p.routes[id].sink = true
	}
	p.sinks = append(p.sinks, row)
}

func (p *MergeFlow) connect() {
	r := p.routes
	base := int32(len(p.coef) + 1)
	for i, e := range p.pairs {
		a, b := e.a, flowAbs(e.b)
		r[a].end++
		r[b].end++
		lev := max(r[a].level, r[b].level) + 1
		r[base+int32(i)].level = lev
		p.depth = max(p.depth, int(lev))
	}
	// Store incoming events as signed target IDs in source order.
	p.to = make([]int32, 2*len(p.pairs))
	var offset int32
	for i := range r {
		n := r[i].end
		r[i].end = offset
		offset += n
	}
	for i, e := range p.pairs {
		a, b := e.a, flowAbs(e.b)
		id := base + int32(i)
		p.to[r[a].end] = id
		r[a].end++
		if e.b < 0 {
			id = -id
		}
		p.to[r[b].end] = id
		r[b].end++
	}
	// Prefix budgets for early release of all remaining guards.
	for _, c := range p.coef {
		if c != 1 {
			p.products++
		}
	}
	p.through = make([]int32, p.depth+1)
	for _, q := range r[base:] {
		p.through[q.level]++
	}
	for h := 1; h <= p.depth; h++ {
		p.through[h] += p.through[h-1]
	}
	// A left operand can pass on an unpaid negation. Protect a fork
	// only if at least two live uses could consume the same saving.
	live := make([]int32, len(r))
	for _, s := range p.sinks {
		if s.mid == s.end && s.src != 0 {
			live[s.src] = 1
			r[s.src].only = true
			if int(s.src) > len(p.coef) {
				p.only++
			}
		}
	}
	positive := append([]int32(nil), live...)
	for i := len(p.pairs) - 1; i >= 0; i-- {
		id := base + int32(i)
		if positive[id] > 0 {
			r[id].live = true
			r[id].positive = positive[id] > 1
			e := p.pairs[i]
			positive[e.a]++
			if e.b > 0 {
				positive[e.b]++
			}
		}
		if live[id] == 0 {
			continue
		}
		r[id].guard = live[id] > 1
		live[p.pairs[i].a]++
	}
}
