//go:build !armprobe

package indexpanel

import (
	"cmp"
	"encoding/binary"
	"math/bits"
	"slices"
)

// StateTreePolicy selects the parent choices independently of the
// partition and the scan. All options keep every distinct final state.
type StateTreePolicy byte

const (
	// StatePrefix removes empty stages and lists biased columns once.
	StatePrefix StateTreePolicy = iota
	// StateParents drops redundant temporary states and groups edges by
	// depth, then by the column added at that edge.
	StateParents
	// StateSweeps uses the same tree but groups edges into passes over
	// the original order. A child can only use a later column in a pass.
	StateSweeps
	// StateCheapest also tries the union with reversed prefixes. Pick
	// per table by stream length, never increasing updates over StatePrefix.
	StateCheapest
	// StatePrune forward-deletes unnecessary broadcasts in StateSweeps.
	StatePrune
	// StateTight includes pruned variants in StateCheapest.
	StateTight
)

type StateTree struct {
	m, k, entries int
	byteRows      bool
	data          []byte
}

// The compiler sees only the sparse program. Each bit denotes a change
// relative to the initial bias, so the same construction covers negative
// deltas and the all-ones state.
type stateSet [2]uint64

func (x stateSet) weight() int           { return bits.OnesCount64(x[0]) + bits.OnesCount64(x[1]) }
func (x stateSet) toggle(j int) stateSet { x[j/64] ^= 1 << (j % 64); return x }
func (x stateSet) has(j int) bool        { return x[j/64]>>(j%64)&1 != 0 }
func stateSetLess(x, y stateSet) int {
	if x[1] != y[1] {
		return cmp.Compare(x[1], y[1])
	}
	return cmp.Compare(x[0], y[0])
}

type stateCode struct {
	columns, ops []byte
	writes       int
	ids          [256]byte
}

func (c *stateCode) record(col byte, add, change []byte) {
	if len(add)+len(change) == 0 {
		return
	}
	// For a reparented tree all 256 old slots can have final-use
	// children in one stage. Split that one exceptional count in two.
	if len(change) > 255 {
		c.record(col, add, change[:255])
		c.record(col, nil, change[255:])
		return
	}
	c.columns = append(c.columns, col)
	c.ops = append(c.ops, byte(len(add)), byte(len(change)))
	c.ops = append(c.ops, add...)
	c.ops = append(c.ops, change...)
	c.writes += len(add) + len(change)
}

func (c *stateCode) cost() int { return len(c.columns) + len(c.ops) }

type stateDAG struct {
	cols, bias []byte
	goal       []stateSet
	present    map[stateSet]bool
	final      map[stateSet]bool
}

// Reconstruct formal sums instead of recovering A. The low seven bits
// of each operand identify B, its high bit indicates subtraction.
func prefixGraph(cols, src []byte) (stateDAG, stateCode, int) {
	var code stateCode
	g := stateDAG{cols: cols, goal: []stateSet{{}}, present: map[stateSet]bool{{}: true}, final: map[stateSet]bool{}}
	pos := 0
	for j, col := range cols {
		if col >= 128 {
			g.bias = append(g.bias, col)
		}
		a, b := int(src[pos]), int(src[pos+1])
		pos += 2
		code.record(col, src[pos:pos+a], src[pos+a:pos+a+b])
		for i, id := range src[pos : pos+a+b] {
			q := g.goal[id].toggle(j)
			g.present[q] = true
			if i < a {
				g.goal = append(g.goal, q)
			} else {
				g.goal[id] = q
			}
		}
		pos += a + b
	}
	for i, v := range g.goal {
		code.ids[i] = byte(i)
		g.final[v] = true
	}
	return g, code, pos
}

func (g *stateDAG) reversePrefixes() {
	for _, v := range g.goal {
		var q stateSet
		for j := len(g.cols) - 1; j >= 0; j-- {
			if v.has(j) {
				q = q.toggle(j)
				g.present[q] = true
			}
		}
	}
}

type stateEdge struct {
	from, to stateSet
	col      int
	phase    int
}

// Pick in descending weight. Within one layer compute popularity once.
// Previously selected parents are free, and late columns break ties.
// The order of Go map iteration cannot change any tie or physical ID.
func (g *stateDAG) parents() []stateEdge {
	levels := make([][]stateSet, len(g.cols)+1)
	required := make(map[stateSet]bool, len(g.goal))
	for _, v := range g.goal {
		levels[v.weight()] = append(levels[v.weight()], v)
		required[v] = true
	}
	var edges []stateEdge
	for depth := len(g.cols); depth > 0; depth-- {
		layer := levels[depth]
		if len(layer) == 0 {
			continue
		}
		slices.SortFunc(layer, stateSetLess)
		popularity := map[stateSet]int{}
		for _, v := range layer {
			for j := range g.cols {
				if v.has(j) {
					popularity[v.toggle(j)]++
				}
			}
		}
		for _, v := range layer {
			best, score := -1, -1
			var parent stateSet
			for j := len(g.cols) - 1; j >= 0; j-- {
				if !v.has(j) {
					continue
				}
				u := v.toggle(j)
				if required[u] {
					best, parent = j, u
					break
				}
				if n := popularity[u]; n > score && g.present[u] {
					best, score, parent = j, n, u
				}
			}
			if best < 0 {
				panic("state without an ancestor")
			}
			if !required[parent] {
				required[parent] = true
				levels[depth-1] = append(levels[depth-1], parent)
			}
			edges = append(edges, stateEdge{parent, v, best, depth})
		}
	}
	return edges
}

// A parent's last child can overwrite it only if that parent is not
// required in the resulting dictionary. Earlier siblings append. Thus
// the slot count grows monotonically and ends at len(goal), even when
// the empty state itself is temporary.
func (g *stateDAG) schedule(edges []stateEdge, sweeps, prune bool) stateCode {
	edges = slices.Clone(edges)
	uses := map[stateSet]int{}
	for i := range edges {
		uses[edges[i].from]++
	}
	if sweeps {
		type rank struct{ phase, col int }
		order := map[stateSet]rank{{}: {0, -1}}
		for i := len(edges) - 1; i >= 0; i-- {
			e := &edges[i]
			p := order[e.from]
			e.phase = p.phase
			if e.col <= p.col {
				e.phase++
			}
			order[e.to] = rank{e.phase, e.col}
		}
	}
	byStage := func(a, b stateEdge) int {
		if a.phase != b.phase {
			return cmp.Compare(a.phase, b.phase)
		}
		if a.col != b.col {
			return cmp.Compare(a.col, b.col)
		}
		return stateSetLess(a.from, b.from)
	}
	slices.SortFunc(edges, byStage)
	if prune {
		prunePasses(edges)
		slices.SortFunc(edges, byStage)
	}
	slots := map[stateSet]byte{{}: 0}
	count := 1
	var result stateCode
	for start := 0; start < len(edges); {
		end := start + 1
		for end < len(edges) && edges[start].phase == edges[end].phase && edges[start].col == edges[end].col {
			end++
		}
		var added, updated [256]byte
		a, b := 0, 0
		for _, e := range edges[start:end] {
			src, ok := slots[e.from]
			if !ok {
				panic("unavailable state parent")
			}
			uses[e.from]--
			if uses[e.from] == 0 && !g.final[e.from] {
				updated[b] = src
				b++
				slots[e.to] = src
				delete(slots, e.from)
			} else {
				added[a] = src
				a++
				slots[e.to] = byte(count)
				count++
			}
		}
		result.record(g.cols[edges[start].col], added[:a], updated[:b])
		start = end
	}
	if count != len(g.goal) {
		panic("state allocation")
	}
	for j, v := range g.goal {
		id, ok := slots[v]
		if !ok {
			panic("missing state")
		}
		result.ids[j] = id
	}
	return result
}

func (g *stateDAG) plan(initial stateCode, policy StateTreePolicy) stateCode {
	if policy == StatePrefix {
		return initial
	}
	edges := g.parents()
	if policy != StateCheapest && policy != StateTight {
		return g.schedule(edges, policy != StateParents, policy == StatePrune)
	}
	best := initial
	for pass := range 2 {
		if pass == 1 {
			g.reversePrefixes()
			edges = g.parents()
		}
		if len(edges) > initial.writes {
			continue
		}
		for _, sweeps := range []bool{false, true} {
			for _, prune := range []bool{false, true} {
				if prune && policy != StateTight {
					continue
				}
				candidate := g.schedule(edges, sweeps, prune)
				if candidate.cost() < best.cost() || candidate.cost() == best.cost() && candidate.writes < best.writes {
					best = candidate
				}
			}
		}
	}
	return best
}

// Reparent consumes the signed prefix program and its references. It
// never needs the input matrix again. The new tree retains no backing
// storage belonging to the source and uses exactly the same scratch.
func (p *StateTables) Reparent(policy StateTreePolicy) (*StateTree, error) {
	if p == nil || !p.sparse || p.m == 0 || policy > StateTight {
		return nil, ErrShape
	}
	data := []byte{p.data[0]}
	src := p.data[1:]
	var ids [8][256]byte
	var sizes [8]int
	for j := range int(p.data[0]) {
		t, n := int(src[0]), 1+int(src[1])
		g, orig, used := prefixGraph(src[3:3+t], src[3+t:])
		src = src[3+t+used:]
		z := g.plan(orig, policy)
		if len(g.goal) != n || z.writes > orig.writes {
			panic("invalid state graph")
		}
		nr := len(z.columns)
		data = append(data, byte(n-1), byte(len(g.bias)), byte(nr), byte(nr>>8))
		data = append(data, g.bias...)
		data = append(data, z.columns...)
		data = append(data, z.ops...)
		ids[j] = z.ids
		sizes[j] = n
	}
	out := p.recode(data, src, &sizes, &ids)
	return &StateTree{m: p.m, k: p.k, entries: p.entries, byteRows: p.byteRows, data: out}, nil
}

func (p *StateTree) Bytes() int    { return len(p.data) }
func (p *StateTree) WorkLen4() int { return 2 * p.entries }

func (p *StateTree) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var d stateLayout
	d.fields = int(p.data[0])
	base := 0
	src := p.data[1:]
	for i := range d.fields {
		n, f, t := int(src[0])+1, int(src[1]), int(binary.LittleEndian.Uint16(src[2:]))
		seed := stateBias(b, src[4:4+f])
		cols := src[4+f : 4+f+t]
		src = src[4+f+t:]
		work := w[2*base : 2*(base+n)]
		if t == 0 {
			putRoundEntry(work, 0, seed)
		} else {
			src = src[stateAppendSeeded(work, b, cols, src, seed):]
		}
		q := bits.Len(uint(n - 1))
		if p.byteRows {
			q = 8
		}
		d.base[i], d.mask[i], d.width[i] = base, (uint64(1)<<q)-1, q
		d.rowBits += q
		base += n
	}
	first := stateRowsNative(dst, w, src, &d)
	if first*4 < len(dst) {
		stateRowsGo(dst, w, src, &d, first)
	}
	return nil
}

func (p *StateTables) recode(data, src []byte, sizes *[8]int, ids *[8][256]byte) []byte {
	var widths [8]int
	width := 0
	for j, n := range sizes[:p.data[0]] {
		q := bits.Len(uint(n - 1))
		if p.byteRows {
			q = 8
		}
		widths[j] = q
		width += q
	}
	out := make([]byte, len(data)+len(src))
	copy(out, data)
	rows := out[len(data):]
	for i := range p.m {
		old := stateWord(src, i*width, width)
		cursor := i * width
		for j, q := range widths[:p.data[0]] {
			k := old & ((uint64(1) << q) - 1)
			old >>= q
			v := uint16(ids[j][k]) << (cursor % 8)
			if v != 0 {
				rows[cursor/8] |= byte(v)
			}
			if v > 255 {
				rows[cursor/8+1] |= byte(v >> 8)
			}
			cursor += q
		}
	}

	return out
}
