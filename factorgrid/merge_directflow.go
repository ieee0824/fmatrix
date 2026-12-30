package factorgrid

import "unsafe"

// MergeDirectFlow keeps the original tree depth for every binary
// expression. A worker can use that depth to identify all repeated
// signed pairs after zero suppression without hashing.
type MergeDirectFlow struct {
	flow  *MergeFlow
	depth []int32
}

// CompileMergeDirectFlow accepts the same dense row-major matrices and
// fixed tree shapes as CompileMergeFlow.
func CompileMergeDirectFlow(a []int64, m, d int, mode MergeMode) (*MergeDirectFlow, error) {
	if !twoSideShape(m, d) || len(a) != m*d || mode != MergeBalanced && mode != MergePrefix {
		return nil, ErrShape
	}
	var e []mergeEntry
	for i, x := range a {
		if x != 0 {
			e = append(e, mergeEntry{i % d, i / d, x})
		}
	}
	return compileDirectFlow(e, m, d, mode)
}

// CompileMergeDirectFlowSparse takes distinct nonzero entries in any
// order. Its construction cost is O(m+d+len(terms)).
func CompileMergeDirectFlowSparse(terms []MergeTerm, m, d int, mode MergeMode) (*MergeDirectFlow, error) {
	if min(m, d) < 1 || max(m, d, len(terms)) > twoSideLimit || mode != MergeBalanced && mode != MergePrefix {
		return nil, ErrShape
	}
	e, err := mergeTerms(terms, m, d, false)
	if err != nil {
		return nil, err
	}
	return compileDirectFlow(e, m, d, mode)
}

func compileDirectFlow(e []mergeEntry, m, d int, mode MergeMode) (*MergeDirectFlow, error) {
	order, err := mergeEntryOrder(e)
	if err != nil {
		return nil, err
	}
	rank, depth, err := sparseDepth(d, m, e, MergeOptions{Mode: mode})
	if err != nil {
		return nil, err
	}
	return emitDirectFlow(e, m, d, order, rank, depth), nil
}

// Keep the depths only for plans opting in to direct addressing.
func emitDirectFlow(e []mergeEntry, m, d int, order, rank []int, depth mergeMax) *MergeDirectFlow {
	p := new(MergeDirectFlow)
	p.flow = emitFlow(e, m, d, order, rank, depth, &p.depth)
	return p
}

// Flow returns the same immutable underlying plan for comparison.
func (p *MergeDirectFlow) Flow() *MergeFlow { return p.flow }

func (p *MergeDirectFlow) Rows() int { return p.flow.m }
func (p *MergeDirectFlow) Cols() int { return p.flow.d }

func (p *MergeDirectFlow) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + p.flow.RetainedBytes() + 4*uint64(cap(p.depth))
}

// A name cannot be both a left and a right operand at the same tree
// depth. A negative tag identifies a temporary left bucket. In that case
// -tag is its head and pos is the next bucket. For a right operand tag
// is the current left name, and pos/neg are signed representative IDs.
type directFlowSlot struct {
	tag, pos, neg int32
}

// MergeDirectFlowWorker batches active pairs by original depth. A worker
// owns its storage and must not be copied or used concurrently.
type MergeDirectFlowWorker struct {
	plan  *MergeDirectFlow
	base  *MergeLazyFlowWorker
	slots []directFlowSlot
	live  int32
}

// NewWorker prepares a reusable direct-address worker. It retains no
// matrix input and requires no per-column allocation.
func (p *MergeDirectFlow) NewWorker() *MergeDirectFlowWorker {
	if p == nil || p.flow == nil || p.flow.m < 1 {
		return nil
	}
	b := p.flow.NewLazyWorker()
	// emitFlow emits pairs from deepest original fork to root.
	if len(p.depth) > 0 && int(p.depth[0]) >= len(b.head) {
		b.head = make([]int32, int(p.depth[0])+1)
	}
	return &MergeDirectFlowWorker{plan: p, base: b, slots: make([]directFlowSlot, len(p.flow.routes))}
}

func (w *MergeDirectFlowWorker) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*w)) + w.base.RetainedBytes() +
		uint64(unsafe.Sizeof(directFlowSlot{}))*uint64(cap(w.slots))
}

// Mul writes y=A*x modulo 2^64. The slices must be disjoint or coincide
// exactly. FlowPositive, FlowGuarded, FlowImmediate and FlowDeferred have
// schedule-independent reference signs. FlowDense is passed through.
// FlowReady and FlowCredit depend on the original event order and return
// ErrShape, as do invalid inputs. A rejected call leaves y and w intact.
func (w *MergeDirectFlowWorker) Mul(y, x []int64, width int, mode MergeFlowMode) (MergeLazyFlowStats, error) {
	var s MergeLazyFlowStats
	if w == nil || w.base == nil || w.plan == nil {
		return s, ErrShape
	}
	switch mode {
	case FlowDense:
		return w.base.Mul(y, x, width, mode)
	case FlowPositive, FlowGuarded, FlowImmediate, FlowDeferred:
	default:
		return s, ErrShape
	}
	p := w.plan.flow
	if width < 1 || width > twoSideLimit || len(x)%width != 0 || len(x)/width != p.d ||
		len(y)%width != 0 || len(y)/width != p.m || len(x) != len(y) && &x[0] == &y[0] {
		return s, ErrShape
	}
	s.Inputs, s.Outputs = uint64(len(x)), uint64(len(y))
	for j := range width {
		w.column(x[j:], width, mode, &s)
		w.base.write(y[j:], width, &s)
		w.release()
	}
	return s, nil
}

func (w *MergeDirectFlowWorker) column(x []int64, stride int, mode MergeFlowMode, s *MergeLazyFlowStats) {
	b := w.base
	p := b.p
	for i := range p.d {
		v := x[i*stride]
		if v == 0 {
			continue
		}
		lo, hi := p.col[i], p.col[i+1]
		s.Leaves += uint64(hi - lo)
		for k := lo; k < hi; k++ {
			z := v
			if a := p.coef[k]; a != 1 {
				z *= a
				s.Products++
			}
			if z != 0 {
				b.store(k+1, z)
				w.send(k+1, k+1, false, mode, s)
			}
		}
	}
	for h := len(b.head) - 1; h >= 0; h-- {
		if head := b.head[h]; head != 0 {
			b.head[h] = 0
			w.batch(flowAbs(head), head < 0, mode, s)
		}
	}
}

// Every sender retains its word and virtual orientation until all
// shallower batches and outputs have consumed it. Link is first a
// pending queue link and then a signed link in the live list.
func (w *MergeDirectFlowWorker) send(id, u int32, negative bool, mode MergeFlowMode, s *MergeLazyFlowStats) {
	b := w.base
	p := b.p
	r := p.routes[id]
	if negative && (mode == FlowImmediate || mode == FlowPositive && r.positive || mode == FlowGuarded && r.guard) {
		u, negative = -u, false
		s.VirtualRepairs++
		s.VirtualNegations++
	}
	b.ref[id] = u
	b.link[id] = w.live + 1
	if negative {
		b.link[id] = -b.link[id]
	}
	w.live = id
	// The signed logical name, not the physical orientation, decides
	// if any key in this batch could differ from the compiled pairs.
	if negative {
		u = -u
	}
	changed := u != id
	targets := p.to[p.routes[id-1].end:r.end]
	s.Edges += uint64(len(targets))
	offset := int32(len(p.coef) + 1)
	for _, t := range targets {
		k := flowAbs(t)
		h := w.plan.depth[k-offset]
		head := b.head[h]
		if b.link[k] == 0 {
			b.link[k] = flowAbs(head) + 1
			if head < 0 || changed {
				b.head[h] = -k
			} else {
				b.head[h] = k
			}
		} else if changed && head > 0 {
			b.head[h] = -head
		}
	}
}

// All input words are final. Singletons need no indexing. If every
// logical source name is unchanged, all two-input keys remain distinct.
func (w *MergeDirectFlowWorker) batch(id int32, changed bool, mode MergeFlowMode, s *MergeLazyFlowStats) {
	b := w.base
	p := b.p
	offset := int32(len(p.coef) + 1)
	var groups int32
	for id != 0 {
		next := b.link[id] - 1
		s.Pairs++
		e := p.pairs[id-offset]
		l, r := e.a, flowAbs(e.b)
		switch {
		case b.ref[r] == 0:
			w.send(id, b.ref[l], b.link[l] < 0, mode, s)
		case b.ref[l] == 0:
			w.send(id, b.ref[r], (b.link[r] < 0) != (e.b < 0), mode, s)
		case !changed:
			w.join(id, e, false, mode, s)
		default:
			left := flowAbs(b.ref[l])
			slot := &w.slots[left]
			if slot.tag >= 0 {
				b.link[id] = 0
				slot.pos = groups
				groups = left
			} else {
				b.link[id] = -slot.tag
			}
			slot.tag = -id
		}
		id = next
	}
	for groups != 0 {
		entry := w.slots[groups]
		w.slots[groups] = directFlowSlot{}
		groups = entry.pos
		for k := -entry.tag; k != 0; {
			next := b.link[k]
			w.join(k, p.pairs[k-offset], true, mode, s)
			k = next
		}
	}
}

// Both children are live. Normalize the key without changing the
// reference schedule's choice of first operand in a subtraction.
func (w *MergeDirectFlowWorker) join(id int32, e flowPair, index bool, mode MergeFlowMode, s *MergeLazyFlowStats) {
	b := w.base
	l, r := e.a, flowAbs(e.b)
	ln, rn := b.link[l] < 0, (b.link[r] < 0) != (e.b < 0)
	a, c := b.ref[l], b.ref[r]
	if ln != rn {
		if ln {
			a = -a
		} else {
			c = -c
		}
	}
	u := id
	if index {
		left := flowAbs(a)
		t := &w.slots[flowAbs(c)]
		if t.tag != left {
			*t = directFlowSlot{tag: left}
		}
		entry := &t.pos
		if (a < 0) != (c < 0) {
			entry = &t.neg
		}
		if *entry != 0 {
			s.Reused++
			u = *entry
			if a < 0 {
				u = -u
			}
		} else if a < 0 {
			*entry = -id
		} else {
			*entry = id
		}
	}
	if u == id {
		if ln && !rn {
			a, c = c, a
		}
		b.store(id, b.add(a, c, s))
		s.Adds++
	}
	if b.value[flowAbs(u)] == 0 {
		s.Cancelled++
		b.link[id] = 0
		return
	}
	w.send(id, u, ln && rn, mode, s)
}

// Slot indices are names of live values, including those left over
// from earlier depths of this column. Only touched names need clearing.
func (w *MergeDirectFlowWorker) release() {
	b := w.base
	for w.live != 0 {
		id := w.live
		w.live = flowAbs(b.link[id]) - 1
		b.link[id], b.ref[id] = 0, 0
		w.slots[id] = directFlowSlot{}
	}
}
