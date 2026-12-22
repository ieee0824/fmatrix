package residual

// StateProduct separates persistent changes from single observations
// in each of two predecessor paths. It owns all its compressed arrays.
// It retains neither the original Plan nor any numerical answers.
type StateProduct struct {
	left *Baseline
	n    int
	// Inner coordinate t indexes a sorted list of changes of the
	// right baseline, then one of point corrections in column order.
	offset, split     []uint32
	entries           []entry
	updates, fallback int
	products          int64
	mixed, wide       bool
	uniform           bool // all persistent right changes occur at column zero
}

// Separate converts a pair of complete, ordered predecessor paths
// without expanding either dense input. Time and space are expected
// O(m+k+n+z) for z input changes. A path that restarts in the middle
// is not a valid input. Any coordinate whose new deltas would round
// keeps its original deltas. See FallbackColumns.
func (p *Plan) Separate() (*StateProduct, error) {
	return p.separate(nil)
}

func (p *Plan) separate(policy *fitPolicy) (*StateProduct, error) {
	for j, v := range p.right.parent {
		if int(v) != j {
			return nil, ErrOptions
		}
	}
	l, err := fromPath(p.Left(), policy)
	if err != nil {
		return nil, err
	}
	r := &p.right
	q := &StateProduct{left: l, n: p.n, offset: make([]uint32, p.k+1), split: make([]uint32, p.k)}
	var longest uint32
	for t := range p.k {
		longest = max(longest, r.offset[t+1]-r.offset[t])
	}
	f := newPathFitter(p.n, longest)
	buf := make([]entry, longest)
	trace := make([]event, 0, longest)
	// Store just the new right events. Allocate exactly once for the
	// retained indices and values after the original lists are read.
	log := make([]entry, 0, len(r.index))
	for t := range p.k {
		beg, end := r.offset[t], r.offset[t+1]
		if beg == end {
			q.split[t], q.offset[t+1] = uint32(len(log)), uint32(len(log))
			continue
		}
		for h := beg; h < end; h++ {
			buf[h-beg] = entry{r.index[h], r.value[h]}
		}
		events, fallback, err := policy.fit(&f, trace[:0], buf[:end-beg], uint32(t))
		if err != nil {
			return nil, err
		}
		if fallback {
			q.fallback++
		}
		for _, e := range events {
			if e.row < 0 {
				log = append(log, entry{uint32(-e.row - 1), e.x})
			}
		}
		q.split[t] = uint32(len(log))
		q.updates += int(q.split[t] - q.offset[t])
		for _, e := range events {
			if e.row >= 0 {
				log = append(log, entry{uint32(e.row), e.x})
			}
		}
		q.offset[t+1] = uint32(len(log))
	}
	if len(log) == cap(log) {
		q.entries = log
	} else {
		q.entries = append(make([]entry, 0, len(log)), log...)
	}
	q.uniform = true
	for t, mid := range q.split {
		if mid > q.offset[t] && q.entries[mid-1].j != 0 {
			q.uniform = false
			break
		}
	}
	for i, mid := range l.split {
		a, b := mid-l.offset[i], l.offset[i+1]-mid
		q.mixed = q.mixed || a != 0 && b != 0
		q.wide = q.wide || max(a, b) > 1
	}
	if q.uniform {
		q.wide = false
	}
	for _, e := range l.entries {
		q.products += int64(q.offset[e.j+1] - q.offset[e.j])
	}
	return q, nil
}

// Left provides the same persistent factor for a changing dense right operand.
func (q *StateProduct) Left() *Baseline { return q.left }

// FallbackColumns counts coordinates requiring a fallback on either
// input. Zero certifies a minimum for the chosen topology (state paths
// or fixed centers); positive counts may still attain that minimum.
func (q *StateProduct) FallbackColumns() int { return q.left.fallback + q.fallback }

// Products returns the exact number of scalar residual products.
func (q *StateProduct) Products() int64 { return q.products }

// ConstantRight reports whether the persistent part of B is constant
// across columns. The point corrections may still vary arbitrarily.
func (q *StateProduct) ConstantRight() bool { return q.uniform }

// Counts returns the numbers of persistent and transient events on A and B.
func (q *StateProduct) Counts() (leftChanges, leftPoints, rightChanges, rightPoints int) {
	return q.left.Changes(), q.left.Corrections(), q.updates, len(q.entries) - q.updates
}

// Bytes counts the retained array payloads, excluding caller scratch and output.
func (q *StateProduct) Bytes() int64 {
	return q.left.Bytes() + 4*(2*int64(q.left.k)+1) + 8*int64(len(q.entries))
}

// WorkFloats gives the number of scratch floats for Mul. A transient row
// and a persistent update must sometimes coexist.
func (q *StateProduct) WorkFloats() int {
	if q.mixed {
		return q.n
	}
	return 0
}

// ScratchWords gives the number of uint64s for recording change positions.
func (q *StateProduct) ScratchWords() int {
	if q.wide {
		return 1 + (q.n-1)/64
	}
	return 0
}

// Unpack restores A and B into disjoint dense slices.
func (q *StateProduct) Unpack(a, b []float32) {
	n := q.n
	if len(b) != q.left.k*n {
		panic(ErrShape)
	}
	q.left.Unpack(a)
	for t, mid := range q.split {
		row := b[t*n : (t+1)*n]
		var v float32
		h := q.offset[t]
		for j := range row {
			if h < mid && q.entries[h].j == uint32(j) {
				v += q.entries[h].x
				h++
			}
			row[j] = v
		}
		for _, e := range q.entries[mid:q.offset[t+1]] {
			row[e.j] += e.x
		}
	}
}

// ProductGrid provides a sufficient certificate of exact FP32 arithmetic
// for Mul and Visit. Each intermediate is a sum of a subset of pairs of
// events at matching inner coordinates.
func (q *StateProduct) ProductGrid() Grid {
	x := make([]Grid, q.left.k)
	for _, e := range q.left.entries {
		x[e.j].term(e.x)
	}
	var g Grid
	for t, a := range x {
		if a.Units == 0 {
			continue
		}
		var b Grid
		for _, e := range q.entries[q.offset[t]:q.offset[t+1]] {
			b.term(e.x)
		}
		g.add(a.Units*b.Units, a.Exponent+b.Exponent)
	}
	return g
}
