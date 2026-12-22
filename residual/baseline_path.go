package residual

// FromPath converts a compressed left operand with every row after
// the first linked to its immediate predecessor. It builds a Baseline
// without recovering the m*k input. A constant run needs at most its
// first two observations: the second forces that value as the anchor,
// and every later observation in the run has zero cost. The expected
// time and space are O(m+k+z) for z changes in the original path.
// Columns whose new representation would round retain the old changes.
func FromPath(l Left) (*Baseline, error) {
	return fromPath(l, nil)
}

func fromPath(l Left, policy *fitPolicy) (*Baseline, error) {
	m, k := l.m, l.k
	if !size(m, k) {
		return nil, ErrShape
	}
	for i, v := range l.data.parent {
		if int(v) != i {
			return nil, ErrOptions
		}
	}
	// Transpose the original change list by counting sort. Each row
	// belongs to one coordinate list once at most. No sorting per list.
	ends := make([]uint32, k)
	for _, t := range l.data.index {
		ends[t]++
	}
	var total, maxRun uint32
	for i, n := range ends {
		ends[i] = total
		total += n
		maxRun = max(maxRun, n)
	}
	stream := make([]entry, total)
	for i := range m {
		for h := l.data.offset[i]; h < l.data.offset[i+1]; h++ {
			t := l.data.index[h]
			stream[ends[t]] = entry{uint32(i), l.data.value[h]}
			ends[t]++
		}
	}
	p := &Baseline{m: m, k: k, offset: make([]uint32, m+1), split: make([]uint32, m)}
	log := make([]event, 0, total)
	f := newPathFitter(m, maxRun)
	var start uint32
	for t, end := range ends {
		if start == end {
			continue
		}
		var fallback bool
		var err error
		log, fallback, err = policy.fit(&f, log, stream[start:end], uint32(t))
		if err != nil {
			return nil, err
		}
		if fallback {
			p.fallback++
		}
		start = end
	}
	p.pack(log)
	return p, nil
}

// Work in the compact coordinate system of the first two observations
// of each run. Append events in the original vertex numbering. A single
// fitter is reused across all nonempty coordinates of one factor.
type pathFitter struct {
	m       uint32
	values  []float32
	indices []int32
	trace   []int
}

func newPathFitter(m int, maxRun uint32) pathFitter {
	width := min(uint32(m), 2*maxRun)
	return pathFitter{uint32(m), make([]float32, 0, width), make([]int32, 0, width), make([]int, 0, maxRun)}
}

func (f *pathFitter) append(log []event, list []entry, t uint32) ([]event, bool, error) {
	// Omit leading zeros, which leave the initial anchor unchanged.
	var x float32
	values, indices := f.values[:0], f.indices[:0]
	for j, e := range list {
		if !exact(x, -e.x) {
			return nil, false, ErrChanges
		}
		x += e.x
		stop := f.m
		if j+1 < len(list) {
			stop = list[j+1].j
		}
		values = append(values, x)
		indices = append(indices, int32(e.j))
		if stop > e.j+1 {
			values = append(values, x)
			indices = append(indices, int32(e.j+1))
		}
	}
	steps := switches(values, make(map[uint32]int), f.trace[:0])
	beg := len(log)
	log, ok := emitColumn(log, t, values, steps)
	if !ok {
		log = log[:beg]
		for _, e := range list {
			log = append(log, event{-int32(e.j) - 1, entry{t, e.x}})
		}
		return log, true, nil
	}
	for j := beg; j < len(log); j++ {
		r := log[j].row
		if r < 0 {
			log[j].row = -indices[-r-1] - 1
		} else {
			log[j].row = indices[r]
		}
	}
	return log, false, nil
}
