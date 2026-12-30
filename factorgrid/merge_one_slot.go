package factorgrid

import "container/heap"

// MergeSlotBounds counts additions per right-hand side in the direction
// in which the tree was built. ByRows means that this is the transpose.
// NoReuse expands every output separately. FullReuse evaluates each
// binary gate once. Named counts sums with two or more direct uses,
// including outputs. FullSlots is the minimum number of such sums that
// must survive between outputs to achieve FullReuse.
//
// At the requested Slots, Lower <= minimum additions <= Upper.
// The two agree for zero slots, one slot, at least FullSlots slots,
// and whenever no named sum depends on another named sum.
type MergeSlotBounds struct {
	ByRows                  bool
	Slots, Named, FullSlots int
	NoReuse, FullReuse      uint64
	Lower, Upper            uint64
}

// OneSlot returns the exact minimum addition count with at most one sum
// carried between consecutive outputs. See SlotBounds for the model.
func (p *MergeTree) OneSlot() (uint64, error) {
	b, err := p.SlotBounds(1)
	return b.Upper, err
}

// SlotBounds analyzes a fixed tree without constructing a new evaluator.
// Outputs are completed in order and cannot be read back. Scaled leaves
// are always available. A sum used at least twice in the original graph
// may be retained only upon reaching it in the current output. Reading it
// skips its subtree; recomputing it instead is allowed. No other sums
// can be precomputed. Slots does not count within-output accumulators.
//
// With s words in the input program (including inputs and outputs),
// one slot takes O(s + occurrences) time, where occurrences counts
// named nodes in one expansion per consecutive run of equal roots.
// For 1 < slots < FullSlots the bounds take O(slots*s*log(s+1)) time
// on the compressed graph. All cases use O(s) temporary words.
func (p *MergeTree) SlotBounds(slots int) (MergeSlotBounds, error) {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || slots < 0 {
		return MergeSlotBounds{}, ErrShape
	}
	a := unpackTape(&p.program)
	b := MergeSlotBounds{ByRows: p.reverse, Slots: slots, FullReuse: uint64(len(a.gates))}
	g := slotGraph{tape: &a, atoms: a.inputs + len(a.products)}
	g.prepare(&b)
	switch {
	case slots == 0:
		b.Lower, b.Upper = b.NoReuse, b.NoReuse
	case slots >= b.FullSlots:
		b.Lower, b.Upper = b.FullReuse, b.FullReuse
	case slots == 1:
		cost := b.NoReuse - g.oneSaving()
		b.Lower, b.Upper = cost, cost
	default:
		flow := newSlotFlow(g, slots)
		b.Lower = b.FullReuse + flow.missed(false)
		if g.nested {
			b.Upper = b.FullReuse + flow.missed(true)
		} else {
			b.Upper = b.Lower
		}
	}
	return b, nil
}

// all counts the entire subtree. own stops just before each named
// descendant. jump skips stretches with a single relevant branch.
// Nonzero graph numbers in jump are one-based indexes into nodes.
type slotNode struct {
	all, own, count, jump int
}

type slotGap struct {
	from, to, gate int
}

type slotGraph struct {
	tape   *tapeGraph
	atoms  int
	nodes  []slotNode
	gaps   []slotGap
	nested bool
}

func (g *slotGraph) jump(w int) int {
	if w <= g.atoms {
		return 0
	}
	return g.nodes[w-g.atoms-1].jump
}

// The first row requiring a gate must compute it. Its two input
// uses at that row are unavoidable, as are all direct output uses.
// Collect these mandatory uses in row order without unfolding the DAG.
func (g *slotGraph) prepare(b *MergeSlotBounds) {
	a := g.tape
	n, m := len(a.gates), len(a.roots)
	g.nodes = make([]slotNode, n)
	first := make([]int, n)
	gapCount := 0
	for i, gate := range a.gates {
		first[i] = m
		v := slotNode{all: 1, own: 1}
		for _, w := range [2]int{gate.x, gate.y} {
			if w <= g.atoms {
				continue
			}
			j := w - g.atoms - 1
			u := g.nodes[j]
			v.all += u.all
			v.count += u.count
			if a.gates[j].uses == 1 {
				v.own += u.own
			}
			if u.jump != 0 {
				if v.jump == 0 {
					v.jump = u.jump
				} else {
					v.jump = i + 1
				}
			}
		}
		if gate.uses > 1 {
			v.jump = i + 1
			v.count++
			b.Named++
			gapCount += gate.uses - 1
			g.nested = g.nested || v.all != v.own
		}
		g.nodes[i] = v
	}
	for t, w := range a.roots {
		if w > g.atoms {
			j := w - g.atoms - 1
			first[j] = min(first[j], t)
			b.NoReuse += uint64(g.nodes[j].all)
		}
	}
	if gapCount == 0 {
		return
	}
	head := make([]int, m)
	for i := n - 1; i >= 0; i-- {
		t := first[i]
		gate := a.gates[i]
		for _, w := range [2]int{gate.x, gate.y} {
			if w > g.atoms {
				j := w - g.atoms - 1
				first[j] = min(first[j], t)
			}
		}
		// After propagation this cell is free for a bucket link.
		first[i], head[t] = head[t], i+1
	}
	if b.Slots > 1 && b.Slots < b.Named {
		g.gaps = make([]slotGap, 0, gapCount)
	}
	last, delta := make([]int, n), make([]int, m)
	use := func(t, w int) {
		i := w - g.atoms - 1
		if i < 0 || a.gates[i].uses < 2 {
			return
		}
		if l := last[i] - 1; l >= 0 {
			delta[l]++
			delta[t]--
			if g.gaps != nil {
				g.gaps = append(g.gaps, slotGap{l, t, i})
			}
		}
		last[i] = t + 1
	}
	for t, root := range a.roots {
		use(t, root)
		for j := head[t]; j != 0; j = first[j-1] {
			use(t, a.gates[j-1].x)
			use(t, a.gates[j-1].y)
		}
	}
	active := 0
	for _, v := range delta {
		active += v
		b.FullSlots = max(b.FullSlots, active)
	}
}

type slotVisit struct {
	gate          int
	closed, score int64
}

// In preorder a hit at position i can leave any earlier node, itself,
// or a node strictly after its subtree. Equivalently, for target j the
// eligible hits are the suffix starting at j and the subtrees ending
// before j. The two scans use the old scores throughout.
func (g *slotGraph) step(row []slotVisit, best []int64, empty int64) int64 {
	for i := range row {
		row[i].closed = 0
	}
	for i, item := range row {
		v := g.nodes[item.gate]
		hit := best[item.gate]
		if hit >= 0 {
			hit += int64(v.all)
		}
		row[i].score = hit
		if j := i + v.count; j < len(row) {
			row[j].closed = max(row[j].closed, hit)
		}
	}
	right := empty
	for i := len(row) - 1; i >= 0; i-- {
		right = max(right, row[i].score)
		row[i].score = right
	}
	left := empty
	for _, item := range row {
		left = max(left, item.closed)
		best[item.gate] = max(left, item.score)
	}
	return right
}

func (g *slotGraph) oneSaving() uint64 {
	best := make([]int64, len(g.nodes))
	for i := range best {
		best[i] = -1 // unreachable
	}
	var empty int64
	var stack []int
	var row []slotVisit
	roots := g.tape.roots
	for t := 0; t < len(roots); {
		v := g.jump(roots[t])
		end := t + 1
		for end < len(roots) && g.jump(roots[end]) == v {
			end++
		}
		repeats := end - t
		t = end
		if v == 0 {
			continue
		}
		row = row[:0]
		stack = append(stack[:0], v)
		for len(stack) > 0 {
			i := stack[len(stack)-1] - 1
			stack = stack[:len(stack)-1]
			gate := g.tape.gates[i]
			if gate.uses > 1 {
				row = append(row, slotVisit{gate: i})
			}
			if y := g.jump(gate.y); y != 0 {
				stack = append(stack, y)
			}
			if x := g.jump(gate.x); x != 0 {
				stack = append(stack, x)
			}
		}
		// For a long run some optimal walk stays in one state
		// between steps 2 and repeats-2. See MERGE_ONE_SLOT.md.
		for pass := 0; pass < min(4, repeats); pass++ {
			if pass == 2 && repeats > 4 {
				for _, item := range row {
					i := item.gate
					best[i] += int64(repeats-4) * int64(g.nodes[i].all)
					empty = max(empty, best[i])
				}
			}
			empty = g.step(row, best, empty)
		}
	}
	return uint64(empty)
}

// One unit of flow follows a slot through time. A path may advance by
// one output for free, or take a capacity-one shortcut for the gain of
// keeping a sum until its next mandatory use. Each shortcut has both
// a start list and an end list, with one-based links.
type slotArc struct {
	next, prev int
	taken      bool
}

type slotFlow struct {
	graph       *slotGraph
	slots       int
	start, end  []int
	arcs        []slotArc
	carry       []int
	parent, via []int
	potential   []int64
	queue       slotQueue
}

func newSlotFlow(g slotGraph, slots int) *slotFlow {
	n := len(g.tape.roots)
	f := &slotFlow{
		graph: &g, slots: slots,
		start: make([]int, n), end: make([]int, n),
		arcs: make([]slotArc, len(g.gaps)), carry: make([]int, n),
		parent: make([]int, n), via: make([]int, n),
		potential: make([]int64, n),
		queue: slotQueue{
			order: make([]int, n), pos: make([]int, n), dist: make([]int64, n),
		},
	}
	for i, e := range g.gaps {
		f.arcs[i].next, f.arcs[i].prev = f.start[e.from], f.end[e.to]
		f.start[e.from], f.end[e.to] = i+1, i+1
	}
	return f
}

func (f *slotFlow) gain(i int, all bool) int64 {
	v := f.graph.nodes[f.graph.gaps[i].gate]
	if all {
		return int64(v.all)
	}
	return int64(v.own)
}

// Missed weight under a slots-fold overlap constraint. For each missed
// gap at least own additions must be redone. Keeping just the selected
// gaps and fully expanding everything else redoes at most all additions
// per miss. The two optimizations may choose different intervals.
func (f *slotFlow) missed(all bool) uint64 {
	var left int64
	clear(f.carry)
	clear(f.potential)
	for i := range f.arcs {
		f.arcs[i].taken = false
		left += f.gain(i, all)
	}
	// Initially all arcs go forward. Maximum gain from the source is
	// a feasible potential for reduced lengths pot[v]-pot[u]-gain.
	pot := f.potential
	last := len(pot) - 1
	for u := 0; u < last; u++ {
		pot[u+1] = max(pot[u+1], pot[u])
		for h := f.start[u]; h != 0; h = f.arcs[h-1].next {
			v := f.graph.gaps[h-1].to
			pot[v] = max(pot[v], pot[u]+f.gain(h-1, all))
		}
	}
	q := &f.queue
	for range f.slots {
		// Every forward time edge still has residual capacity, so
		// all vertices are reachable and the next gain is nonnegative.
		q.reset()
		for q.Len() != 0 {
			u := heap.Pop(q).(int)
			if u < last {
				f.relax(u, u+1, 0, 0)
			}
			if u > 0 && f.carry[u-1] != 0 {
				f.relax(u, u-1, 0, 0)
			}
			for h := f.start[u]; h != 0; h = f.arcs[h-1].next {
				if !f.arcs[h-1].taken {
					f.relax(u, f.graph.gaps[h-1].to, h, f.gain(h-1, all))
				}
			}
			for h := f.end[u]; h != 0; h = f.arcs[h-1].prev {
				if f.arcs[h-1].taken {
					f.relax(u, f.graph.gaps[h-1].from, h, -f.gain(h-1, all))
				}
			}
		}
		for i := range pot {
			pot[i] -= q.dist[i]
		}
		if pot[last] == 0 {
			break
		}
		left -= pot[last]
		for v := last; v != 0; {
			u := f.parent[v]
			if h := f.via[v]; h != 0 {
				e := &f.arcs[h-1]
				e.taken = !e.taken
			} else if u < v {
				f.carry[u]++
			} else {
				f.carry[v]--
			}
			v = u
		}
	}
	return uint64(left)
}

func (f *slotFlow) relax(u, v, h int, gain int64) {
	q := &f.queue
	d := q.dist[u] + f.potential[v] - f.potential[u] - gain
	if d < q.dist[v] {
		f.parent[v], f.via[v] = u, h
		q.dist[v] = d
		heap.Fix(q, q.pos[v])
	}
}

type slotQueue struct {
	order, pos []int
	dist       []int64
}

func (q *slotQueue) reset() {
	q.order = q.order[:len(q.pos)]
	for i := range q.order {
		q.order[i], q.pos[i], q.dist[i] = i, i, 1<<62
	}
	q.dist[0] = 0 // already in heap order
}

func (q *slotQueue) Len() int           { return len(q.order) }
func (q *slotQueue) Less(i, j int) bool { return q.dist[q.order[i]] < q.dist[q.order[j]] }
func (q *slotQueue) Swap(i, j int) {
	a, b := q.order[i], q.order[j]
	q.order[i], q.order[j] = b, a
	q.pos[a], q.pos[b] = j, i
}
func (q *slotQueue) Push(x any) {
	v := x.(int)
	q.pos[v] = q.Len()
	q.order = append(q.order, v)
}
func (q *slotQueue) Pop() any {
	n := q.Len() - 1
	v := q.order[n]
	q.order = q.order[:n]
	q.pos[v] = -1
	return v
}
