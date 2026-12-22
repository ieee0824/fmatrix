package residual

// FromPath converts a compressed left operand with every row after
// the first linked to its immediate predecessor. It builds a Baseline
// without recovering the m*k input. A constant run needs at most its
// first two observations: the second forces that value as the anchor,
// and every later observation in the run has zero cost. The expected
// time and space are O(m+k+z) for z changes in the original path.
// Columns whose new representation would round retain the old changes.
func FromPath(l Left) (*Baseline, error) {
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
	width := min(uint32(m), 2*maxRun)
	values := make([]float32, 0, width)
	indices := make([]int32, 0, width)
	trace := make([]int, 0, maxRun)
	var start uint32
	for t, end := range ends {
		if start == end {
			continue
		}
		list := stream[start:end]
		start = end
		// Omit leading zeros, which leave the initial anchor unchanged.
		var x float32
		values, indices = values[:0], indices[:0]
		for j, e := range list {
			if !exact(x, -e.x) {
				return nil, ErrChanges
			}
			x += e.x
			stop := uint32(m)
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
		steps := switches(values, make(map[uint32]int), trace[:0])
		beg := len(log)
		var ok bool
		log, ok = emitColumn(log, uint32(t), values, steps)
		if ok {
			for j := beg; j < len(log); j++ {
				r := log[j].row
				if r < 0 {
					log[j].row = -indices[-r-1] - 1
				} else {
					log[j].row = indices[r]
				}
			}
		} else {
			p.fallback++
			log = log[:beg]
			for _, e := range list {
				log = append(log, event{-int32(e.j) - 1, entry{uint32(t), e.x}})
			}
		}
	}
	p.pack(log)
	return p, nil
}
