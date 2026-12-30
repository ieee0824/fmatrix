package factorgrid

import "unsafe"

// MergeLazyFlowStats embeds the actual arithmetic counts. Repairs counts
// physical negations before the output pass. Reused counts binary
// operations avoided by recognizing a previous pair in this RHS column.
// Pairs, Edges and Cancelled are logical events, including cache hits.
type MergeLazyFlowStats struct {
	MergeFlowStats
	VirtualRepairs, VirtualNegations, Reused uint64
}

// Reference reconstructs the stats of the corresponding MergeFlowWorker
// on the same input and policy. It does not rerun the multiplication.
func (s MergeLazyFlowStats) Reference() MergeFlowStats {
	g := s.MergeFlowStats
	g.Adds += s.Reused
	g.Repairs = s.VirtualRepairs
	g.Negations = s.VirtualNegations
	return g
}

// A nil pair cache needs no table, hashing or separate initialization.
// Interning a sum is optional. The cache must forget all names between
// RHS columns and leave every existing name valid until the column ends.
type lazyFlowCache interface {
	findOrInsert(a, b, id int32) int32
	reset()
	retainedBytes() uint64
}

// MergeLazyFlowWorker follows the signs and event order of a reference
// MergeFlowWorker. A sign correction creates a signed reference first.
// Its opposite value is computed once, only if actually needed.
// Do not copy a worker or use it concurrently.
type MergeLazyFlowWorker struct {
	p               *MergeFlow
	value, opposite []int64
	ref, link, head []int32
	cache           lazyFlowCache
}

// NewLazyWorker allocates reusable scratch space for one column.
// Active expressions with only one surviving operand reuse its name.
// Binary expressions receive fresh names. No hash table is needed.
func (p *MergeFlow) NewLazyWorker() *MergeLazyFlowWorker {
	if p == nil || p.m <= 0 {
		return nil
	}
	n := len(p.routes)
	return &MergeLazyFlowWorker{
		p:     p,
		value: make([]int64, n), opposite: make([]int64, n),
		ref: make([]int32, n), link: make([]int32, n),
		head: make([]int32, p.depth+1),
	}
}

// RetainedBytes excludes the immutable plan and allocator rounding.
func (w *MergeLazyFlowWorker) RetainedBytes() uint64 {
	n := uint64(unsafe.Sizeof(*w)) + 8*(uint64(cap(w.value))+uint64(cap(w.opposite))) +
		4*(uint64(cap(w.ref))+uint64(cap(w.link))+uint64(cap(w.head)))
	if w.cache != nil {
		n += w.cache.retainedBytes()
	}
	return n
}

// Mul writes y=A*x modulo 2^64. As with MergeFlowWorker.Mul, pass either
// disjoint slices or the very same slice, all in row-major order.
// FlowDense is passed through unchanged for comparisons.
// Invalid shapes or policies leave the worker and output untouched.
func (w *MergeLazyFlowWorker) Mul(y, x []int64, width int, mode MergeFlowMode) (MergeLazyFlowStats, error) {
	var s MergeLazyFlowStats
	if w == nil || w.p == nil || mode > FlowReady || width < 1 || width > twoSideLimit ||
		len(x)%width != 0 || len(x)/width != w.p.d || len(y)%width != 0 || len(y)/width != w.p.m ||
		(len(x) != len(y) && &x[0] == &y[0]) {
		return s, ErrShape
	}
	if mode == FlowDense {
		d := MergeFlowWorker{p: w.p, val: w.value, link: w.link, head: w.head}
		g, err := d.Mul(y, x, width, mode)
		s.MergeFlowStats = g
		s.VirtualNegations = g.Negations
		return s, err
	}
	s.Inputs, s.Outputs = uint64(len(x)), uint64(len(y))
	for j := range width {
		w.column(x[j:], width, mode, &s)
		w.write(y[j:], width, &s)
		if w.cache != nil {
			w.cache.reset()
		}
	}
	return s, nil
}

// Only the current column's leaf and actual binary results receive
// names. A name always stores its initial orientation in value, even
// when a consumer asks for a negative virtual reference. Nonzero
// opposite marks an available second orientation. Zeros never propagate.
func (w *MergeLazyFlowWorker) store(id int32, v int64) {
	w.value[id] = v
	w.opposite[id] = 0
	if v == -1<<63 {
		w.opposite[id] = v
	}
}

// a is always a word of the reference run. b may be a word or its
// negative. If neither can be added directly, materialize a, NEVER an
// arbitrary choice between a and b: b could be negated by a minus edge,
// whereas a has already been paid for by the reference schedule.
func (w *MergeLazyFlowWorker) add(a, b int32, s *MergeLazyFlowStats) int64 {
	if a > 0 {
		if b > 0 {
			return w.value[a] + w.value[b]
		}
		return w.value[a] - w.value[-b]
	}
	if b > 0 {
		return w.value[b] - w.value[-a]
	}
	if v := w.opposite[-a]; v != 0 {
		return v - w.value[-b]
	}
	if v := w.opposite[-b]; v != 0 {
		return v - w.value[-a]
	}
	v := -w.value[-a]
	w.opposite[-a] = v
	s.Negations++
	s.Repairs++
	return v - w.value[-b]
}

func (w *MergeLazyFlowWorker) column(x []int64, stride int, mode MergeFlowMode, s *MergeLazyFlowStats) {
	p := w.p
	start := s.Products + s.Adds + s.Reused + s.VirtualRepairs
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
				w.store(k+1, z)
				w.send(k+1, k+1, false, s)
			}
		}
	}
	for h := 1; h < len(w.head); h++ {
		guarded := mode == FlowGuarded
		if mode == FlowCredit {
			// Replay virtual charges, including suppressed repairs
			// and any reused pairs at later levels.
			used := s.Products + s.Adds + s.Reused + s.VirtualRepairs - start
			guarded = uint64(p.products)+uint64(p.through[h]) < used+uint64(p.only)
			if !guarded {
				mode = FlowDeferred
			}
		}
		id := w.head[h]
		w.head[h] = 0
		for id != 0 {
			s.Pairs++
			next, u := w.link[id], w.ref[id]
			w.ref[id] = 0
			if u != 0 {
				neg := next < 0
				if neg && (guarded && p.routes[id].guard || mode >= FlowImmediate && w.normalize(id, mode, s)) {
					// Change the virtual word, never negate the data here.
					neg, u = false, -u
					s.VirtualRepairs++
					s.VirtualNegations++
				}
				w.send(id, u, neg, s)
			}
			id = flowAbs(next) - 1
		}
	}
}

// ref[k] holds the reference run's pending physical word as a signed
// name. The sign of link[k] is a distinct bit: it is the reference
// orientation of that word. Readiness depends on the latter bit.
func (w *MergeLazyFlowWorker) normalize(id int32, mode MergeFlowMode, s *MergeLazyFlowStats) bool {
	if mode == FlowImmediate {
		return true
	}
	p := w.p
	r := p.routes[id]
	if !r.positive || mode == FlowPositive {
		return r.positive
	}
	found := r.only
	for _, k := range p.to[p.routes[id-1].end:r.end] {
		s.Probes++
		if k < 0 || !p.routes[k].live || w.ref[k] != 0 && w.link[k] > 0 {
			continue
		}
		if found {
			return true
		}
		found = true
	}
	return false
}

func (w *MergeLazyFlowWorker) send(id, u int32, negative bool, s *MergeLazyFlowStats) {
	p := w.p
	r := p.routes[id]
	if r.sink {
		w.ref[id] = u
		w.link[id] = 1
		if negative {
			w.link[id] = -1
		}
	}
	targets := p.to[p.routes[id-1].end:r.end]
	s.Edges += uint64(len(targets))
	for _, t := range targets {
		k := flowAbs(t)
		neg := negative != (t < 0)
		a := w.ref[k]
		if a == 0 {
			h := p.routes[k].level
			q := w.head[h] + 1
			if neg {
				q = -q
			}
			w.link[k] = q
			w.head[h] = k
			w.ref[k] = u
			continue
		}
		b := u
		if (w.link[k] < 0) != neg {
			if neg {
				b = -b
			} else {
				a, b = b, -a
				w.link[k] = -w.link[k]
			}
		}
		if w.cache != nil {
			if old := w.cache.findOrInsert(a, b, k); old != 0 {
				s.Reused++
				if w.value[flowAbs(old)] == 0 {
					old = 0
					s.Cancelled++
				}
				w.ref[k] = old
				continue
			}
		}
		z := w.add(a, b, s)
		s.Adds++
		w.store(k, z)
		if z == 0 {
			s.Cancelled++
			w.ref[k] = 0
		} else {
			w.ref[k] = k
		}
	}
}

func (w *MergeLazyFlowWorker) read(u int32, s *MergeLazyFlowStats) int64 {
	if u > 0 {
		return w.value[u]
	}
	if z := w.opposite[-u]; z != 0 {
		return z
	}
	z := -w.value[-u]
	w.opposite[-u] = z
	s.Negations++
	return z
}

func (w *MergeLazyFlowWorker) write(y []int64, stride int, s *MergeLazyFlowStats) {
	p := w.p
	var from int32
	for _, sink := range p.sinks {
		id, mid, end := sink.src, sink.mid, sink.end
		u := w.ref[id]
		w.ref[id] = 0
		var pos, neg int64
		if u != 0 {
			if w.link[id] < 0 {
				u = -u
				if from < mid {
					s.VirtualNegations++
				}
			} else if mid < end {
				s.VirtualNegations++
			}
			if from < mid {
				pos = w.read(u, s)
			}
			if mid < end {
				neg = w.read(-u, s)
			}
		}
		for _, i := range p.rows[from:mid] {
			y[int(i)*stride] = pos
		}
		for _, i := range p.rows[mid:end] {
			y[int(i)*stride] = neg
		}
		from = end
	}
}
