package factorgrid

import "unsafe"

// MergeFlatFlow executes precisely the signed gates of one MergeFlow in
// a static order. It has no activation tests, reverse edges or counters
// in its inner loops. The immutable plan owns its data independently of
// the source. Distinct calls may run concurrently with separate work.
type MergeFlatFlow struct {
	d      int
	input  []int32    // unit leaves, then scaled leaves
	coef   []int64    // coefficients of the scaled suffix
	pairs  []flowPair // absolute source slots in execution order
	ends   []int32    // cumulative pair counts, negative for subtraction
	negate []int32    // one slot per output expression needing its negative
	output []int32    // result slots in physical row order
}

func (p *MergeFlatFlow) Rows() int { return len(p.output) }
func (p *MergeFlatFlow) Cols() int { return p.d }

// Runs counts nonempty, single-sign stretches of binary operations.
func (p *MergeFlatFlow) Runs() int { return len(p.ends) }

// RetainedBytes excludes compiler temporaries, the source MergeFlow,
// work, caller inputs and outputs, and allocator rounding.
func (p *MergeFlatFlow) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*(uint64(cap(p.coef))+uint64(cap(p.pairs))) +
		4*(uint64(cap(p.input))+uint64(cap(p.ends))+uint64(cap(p.negate))+uint64(cap(p.output)))
}

// Phase zero has the chosen starting sign. Each binary expression can
// enter the larger of its children's phases if that sign is correct,
// or the next phase otherwise. Leaves are ready before phase zero.
// Induction gives the earliest possible phase in any schedule starting
// with that sign. Equal phases keep the source topological order.
// The prefix of slots belonging to leaves must still be zero.
func flatPhases(pairs []flowPair, slots []int32, subtract bool) int {
	first := len(slots) - len(pairs)
	last := int32(-1)
	for i, e := range pairs {
		phase := max(slots[e.a], slots[flowAbs(e.b)])
		minus := subtract != (phase&1 != 0)
		if minus != (e.b < 0) {
			phase++
		}
		slots[first+i] = phase
		last = max(last, phase)
	}
	return int(last + 1)
}

// Flat reorders an existing circuit, including a tree chosen by Train.
// Trying both initial signs minimizes Runs over topological schedules
// with the given pair orientations. It does not optimize wall time.
// For L leaves, B pairs and m outputs this takes O(d+L+B+m) time.
// The only temporary array is 1+L+B int32s. The input is unchanged.
func (p *MergeFlow) Flat() *MergeFlatFlow {
	if p == nil || p.m < 1 || p.d < 1 {
		return nil
	}
	first := 1 + len(p.coef)
	// Use the phase labels as the old-to-new slot map. An expression
	// loses its phase only after its own destination is known.
	slots := make([]int32, first+len(p.pairs))
	plus := flatPhases(p.pairs, slots, false)
	minus := flatPhases(p.pairs, slots, true)
	subtract := minus <= plus
	if !subtract {
		flatPhases(p.pairs, slots, false)
	}
	negs := 0
	for _, sink := range p.sinks {
		if sink.mid != sink.end {
			negs++
		}
	}
	f := &MergeFlatFlow{
		d: p.d, input: make([]int32, len(p.coef)), coef: make([]int64, p.products),
		pairs: make([]flowPair, len(p.pairs)), ends: make([]int32, min(plus, minus)),
		negate: make([]int32, negs), output: make([]int32, p.m),
	}
	units := len(f.input) - len(f.coef)
	u, scaled := 0, 0
	for col := range p.d {
		for j := p.col[col]; j < p.col[col+1]; j++ {
			k := u
			if c := p.coef[j]; c == 1 {
				u++
			} else {
				k = units + scaled
				f.coef[scaled] = c
				scaled++
			}
			f.input[k] = int32(col)
			slots[j+1] = int32(k + 1)
		}
	}
	// Stable counting sort. First use ends as cursors, then as the
	// signed cumulative ends. Every operand is already renumbered.
	for _, phase := range slots[first:] {
		f.ends[phase]++
	}
	var pos int32
	for i, n := range f.ends {
		f.ends[i], pos = pos, pos+n
	}
	for i, e := range p.pairs {
		stage := slots[first+i]
		k := f.ends[stage]
		f.ends[stage]++
		f.pairs[k] = flowPair{slots[e.a], slots[flowAbs(e.b)]}
		slots[first+i] = int32(first) + k
	}
	for i := range f.ends {
		if subtract {
			f.ends[i] = -f.ends[i]
		}
		subtract = !subtract
	}
	// Negate once even when many physical outputs use the same sign.
	// Slot 0 remains the unique zero and may feed any empty rows.
	var from int32
	neg := 0
	for _, sink := range p.sinks {
		id := slots[sink.src]
		for _, row := range p.rows[from:sink.mid] {
			f.output[row] = id
		}
		if sink.mid < sink.end {
			f.negate[neg] = id
			to := int32(len(slots) + neg)
			for _, row := range p.rows[sink.mid:sink.end] {
				f.output[row] = to
			}
			neg++
		}
		from = sink.end
	}
	return f
}

// WorkLen returns the number of int64 words required for one or four
// right-hand sides. A nil plan or unsupported width returns zero.
func (p *MergeFlatFlow) WorkLen(width int) int {
	if p == nil || p.d < 1 || (width != 1 && width != 4) {
		return 0
	}
	return width * (1 + len(p.input) + len(p.pairs) + len(p.negate))
}

// Stats is the same static count as FlowDense, available independently
// of Mul in constant time. Unsupported widths return the zero value.
func (p *MergeFlatFlow) Stats(width int) MergeFlowStats {
	if p.WorkLen(width) == 0 {
		return MergeFlowStats{}
	}
	n := uint64(width)
	pairs := n * uint64(len(p.pairs))
	return MergeFlowStats{
		Products: n * uint64(len(p.coef)), Adds: pairs, Negations: n * uint64(len(p.negate)),
		Inputs: n * uint64(p.d), Outputs: n * uint64(len(p.output)), Leaves: n * uint64(len(p.input)),
		Edges: 2 * pairs, Pairs: pairs,
	}
}

// Mul writes y=A*x modulo 2^64 for row-major slices and width 1 or 4.
// x and y may coincide exactly or be disjoint. Work must be disjoint
// from both and may contain arbitrary data on entry. Each used slot,
// including the constant zero, is assigned exactly once. No allocation
// or post-pass clearing is required.
func (p *MergeFlatFlow) Mul(y, x []int64, width int, work []int64) error {
	n := p.WorkLen(width)
	if n == 0 || len(work) < n || len(x) != p.d*width || len(y) != len(p.output)*width ||
		(len(x) != len(y) && &x[0] == &y[0]) || &work[0] == &x[0] || &work[0] == &y[0] {
		return ErrShape
	}
	if width == 1 {
		p.single(y, x, work[:n])
	} else {
		p.four(y, x, work[:n])
	}
	return nil
}

func (p *MergeFlatFlow) single(y, x, v []int64) {
	v[0] = 0
	units := len(p.input) - len(p.coef)
	for i, col := range p.input[:units] {
		v[1+i] = x[col]
	}
	for i, c := range p.coef {
		v[1+units+i] = c * x[p.input[units+i]]
	}
	first := 1 + len(p.input)
	lo := 0
	for _, stop := range p.ends {
		hi := int(flowAbs(stop))
		dst := v[first+lo : first+hi]
		if stop > 0 {
			for i, e := range p.pairs[lo:hi] {
				dst[i] = v[e.a] + v[e.b]
			}
		} else {
			for i, e := range p.pairs[lo:hi] {
				dst[i] = v[e.a] - v[e.b]
			}
		}
		lo = hi
	}
	for i, id := range p.negate {
		v[first+lo+i] = -v[id]
	}
	for i, id := range p.output {
		y[i] = v[id]
	}
}

// One checked slice-to-array conversion per four-word row. Every lane
// of both operands is read before writing the new destination.
func flatFlowRow(v []int64, i int) *[4]int64 {
	return (*[4]int64)(v[4*i:])
}

func (p *MergeFlatFlow) four(y, x, v []int64) {
	*flatFlowRow(v, 0) = [4]int64{}
	units := len(p.input) - len(p.coef)
	for i, col := range p.input[:units] {
		*flatFlowRow(v, 1+i) = *flatFlowRow(x, int(col))
	}
	for i, c := range p.coef {
		u := flatFlowRow(x, int(p.input[units+i]))
		*flatFlowRow(v, 1+units+i) = [4]int64{c * u[0], c * u[1], c * u[2], c * u[3]}
	}
	first := 1 + len(p.input)
	lo := 0
	for _, stop := range p.ends {
		hi := int(flowAbs(stop))
		if stop > 0 {
			for i, e := range p.pairs[lo:hi] {
				a, b := flatFlowRow(v, int(e.a)), flatFlowRow(v, int(e.b))
				*flatFlowRow(v, first+lo+i) = [4]int64{a[0] + b[0], a[1] + b[1], a[2] + b[2], a[3] + b[3]}
			}
		} else {
			for i, e := range p.pairs[lo:hi] {
				a, b := flatFlowRow(v, int(e.a)), flatFlowRow(v, int(e.b))
				*flatFlowRow(v, first+lo+i) = [4]int64{a[0] - b[0], a[1] - b[1], a[2] - b[2], a[3] - b[3]}
			}
		}
		lo = hi
	}
	for i, id := range p.negate {
		u := flatFlowRow(v, int(id))
		*flatFlowRow(v, first+lo+i) = [4]int64{-u[0], -u[1], -u[2], -u[3]}
	}
	for i, id := range p.output {
		*flatFlowRow(y, i) = *flatFlowRow(v, int(id))
	}
}
