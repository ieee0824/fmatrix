package factorgrid

import "unsafe"

// MergeFlowMode selects how to evaluate the same signed circuit.
type MergeFlowMode uint8

const (
	// FlowGuarded sends only nonzero results and prevents duplicated
	// charges for postponed signs. Arithmetic never exceeds FlowDense.
	FlowGuarded MergeFlowMode = iota
	// FlowDeferred omits the guards. More output negations can result.
	FlowDeferred
	// FlowDense evaluates every product and pair in topological order.
	FlowDense
	// FlowCredit stops enforcing signs once the savings already
	// cover every possible additional output sign in this column.
	FlowCredit
	// FlowImmediate normalizes each negative singleton at its gate.
	FlowImmediate
	// FlowPositive protects all live positive edges. Its negations
	// never exceed FlowImmediate, even for a single input column.
	FlowPositive
	// FlowReady ignores a recipient with an arrived positive operand.
	FlowReady
)

// MergeFlowStats counts numerical operations separately from visits.
// Repairs are already included in Negations. Edges counts logical
// operand uses, two per dense pair or one per active contribution.
type MergeFlowStats struct {
	Products, Adds, Negations, Repairs                       uint64
	Inputs, Outputs, Leaves, Edges, Pairs, Cancelled, Probes uint64
}

func (s MergeFlowStats) Operations() uint64 { return s.Products + s.Adds + s.Negations }

// A MergeFlowWorker reuses zeroed storage between independent calls.
// Do not copy a worker or use it concurrently. Its plan remains immutable.
type MergeFlowWorker struct {
	p          *MergeFlow
	val        []int64
	link, head []int32
}

func (p *MergeFlow) NewWorker() *MergeFlowWorker {
	if p == nil || p.m <= 0 {
		return nil
	}
	n := len(p.routes)
	return &MergeFlowWorker{p, make([]int64, n), make([]int32, n), make([]int32, p.depth+1)}
}

func (w *MergeFlowWorker) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*w)) + uint64(cap(w.val))*8 +
		4*(uint64(cap(w.head))+uint64(cap(w.link)))
}

// Mul writes y=A*x in row-major order, with arithmetic modulo 2^64.
// x and y must be disjoint or coincide exactly. No allocation is
// required. Invalid shapes or policies leave y and the worker alone.
func (w *MergeFlowWorker) Mul(y, x []int64, width int, mode MergeFlowMode) (MergeFlowStats, error) {
	var s MergeFlowStats
	if w == nil || w.p == nil || mode > FlowReady || width < 1 || width > twoSideLimit ||
		len(x)%width != 0 || len(x)/width != w.p.d || len(y)%width != 0 || len(y)/width != w.p.m ||
		(len(x) != len(y) && &x[0] == &y[0]) {
		return s, ErrShape
	}
	s.Inputs, s.Outputs = uint64(len(x)), uint64(len(y))
	for j := range width {
		if mode == FlowDense {
			w.dense(x[j:], width, &s)
		} else {
			w.sparse(x[j:], width, mode, &s)
		}
		w.write(y[j:], width, mode, &s)
		if mode == FlowDense {
			clear(w.val)
		}
	}
	return s, nil
}

func (w *MergeFlowWorker) dense(x []int64, stride int, s *MergeFlowStats) {
	p := w.p
	s.Leaves += uint64(len(p.coef))
	s.Pairs += uint64(len(p.pairs))
	s.Edges += uint64(len(p.to))
	s.Adds += uint64(len(p.pairs))
	for i := range p.d {
		v := x[i*stride]
		for k := p.col[i]; k < p.col[i+1]; k++ {
			a := p.coef[k]
			z := v
			if a != 1 {
				z *= a
				s.Products++
			}
			w.val[k+1] = z
		}
	}
	start := len(p.coef) + 1
	for i, e := range p.pairs {
		v := w.val[e.a]
		if e.b < 0 {
			v -= w.val[-e.b]
		} else {
			v += w.val[e.b]
		}
		w.val[start+i] = v
	}
}

func (w *MergeFlowWorker) sparse(x []int64, stride int, mode MergeFlowMode, s *MergeFlowStats) {
	p := w.p
	start := s.Products + s.Adds + s.Repairs
	for i := range p.d {
		v := x[i*stride]
		if v == 0 {
			continue
		}
		lo, hi := p.col[i], p.col[i+1]
		s.Leaves += uint64(hi - lo)
		for k := lo; k < hi; k++ {
			a := p.coef[k]
			z := v
			if a != 1 {
				z *= a
				s.Products++
			}
			if z != 0 {
				w.send(k+1, z, false, s)
			}
		}
	}
	// Every used operand has strictly smaller level. A target visited
	// here is final, even if only one of its children ever arrived.
	for h := 1; h < len(w.head); h++ {
		guarded := mode == FlowGuarded
		if mode == FlowCredit {
			// Adds already includes any early arrivals at later levels.
			// Charging them here can only underestimate the available credit.
			used := s.Products + s.Adds + s.Repairs - start
			guarded = uint64(p.products)+uint64(p.through[h]) < used+uint64(p.only)
			if !guarded {
				mode = FlowDeferred
			}
		}
		id := w.head[h]
		w.head[h] = 0
		for id != 0 {
			s.Pairs++
			next, z := w.link[id], w.val[id]
			w.val[id] = 0
			if z != 0 {
				neg := next < 0
				if neg && (guarded && p.routes[id].guard || mode >= FlowImmediate && w.normalize(id, mode, s)) {
					neg = false
					z = -z
					s.Negations++
					s.Repairs++
				}
				w.send(id, z, neg, s)
			}
			id = flowAbs(next) - 1
		}
	}
}

// The list link stores the sign of the pending term. Each target has
// exactly two input edges: if their two nonzero values cancel, no third
// event can mistake the zero for a fresh target.
func (w *MergeFlowWorker) send(id int32, v int64, negative bool, s *MergeFlowStats) {
	p := w.p
	r := p.routes[id]
	if r.sink {
		w.val[id] = v
		if negative {
			w.link[id] = -1
		} else {
			w.link[id] = 1
		}
	}
	targets := p.to[p.routes[id-1].end:r.end]
	s.Edges += uint64(len(targets))
	for _, t := range targets {
		k := flowAbs(t)
		neg := negative != (t < 0)
		a := w.val[k]
		if a == 0 {
			h := p.routes[k].level
			q := w.head[h] + 1
			if neg {
				q = -q
			}
			w.link[k] = q
			w.head[h] = k
			w.val[k] = v
			continue
		}
		// With opposite signs, subtract in the order that leaves a
		// positive orientation. Two negative operands retain their sign.
		s.Adds++
		if (w.link[k] < 0) == neg {
			a += v
		} else if neg {
			a -= v
		} else {
			a = v - a
			w.link[k] = -w.link[k]
		}
		if a == 0 {
			s.Cancelled++
		}
		w.val[k] = a
	}
}

func (w *MergeFlowWorker) write(y []int64, stride int, mode MergeFlowMode, s *MergeFlowStats) {
	p := w.p
	var from int32
	for _, sink := range p.sinks {
		id, mid, end := sink.src, sink.mid, sink.end
		v := w.val[id]
		w.val[id] = 0
		pos, neg := v, v
		if mode == FlowDense || v != 0 {
			if mode != FlowDense && w.link[id] < 0 {
				if from < mid {
					pos = -v
					s.Negations++
				}
			} else if mid < end {
				neg = -v
				s.Negations++
			}
		}
		for _, k := range p.rows[from:mid] {
			y[int(k)*stride] = pos
		}
		for _, k := range p.rows[mid:end] {
			y[int(k)*stride] = neg
		}
		from = end
	}
}

// Only inspect recipients of a nonzero negative value. This second
// pass reads at most one additional entry per active edge overall.
func (w *MergeFlowWorker) normalize(id int32, mode MergeFlowMode, s *MergeFlowStats) bool {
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
		if k < 0 || !p.routes[k].live {
			continue
		}
		// Both operands are below k in level. If a positive operand
		// has already arrived, k cannot pass on a negative orientation.
		if w.val[k] != 0 && w.link[k] > 0 {
			continue
		}
		if found {
			return true
		}
		found = true
	}
	return false
}
