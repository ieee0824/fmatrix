package factorgrid

// Lexicographic order on row prefixes, newest coordinate first.
// An all-zero sentinel (ID 0) precedes all actual outputs (IDs 1..n).
// The adjacent mismatch is one plus the last position of disagreement,
// or zero for an exact tie. The representative of every nonzero class
// on [l,h] is its first row in order, exactly those with mismatch > l.
type mergeStream struct {
	mergeSource
	order, mismatch, last, cursor []int
	delta                         []int
}

func (s mergeSource) stream() mergeStream {
	n := s.outputs + 1
	z := mergeStream{s, make([]int, n), make([]int, n), make([]int, n), make([]int, n), make([]int, s.leaves*s.leaves)}
	for i := range z.order {
		z.order[i] = i
	}
	return z
}

func (z *mergeStream) advance(h int) {
	cell := func(i, id int) int64 {
		if id == 0 {
			return 0
		}
		return z.data[i*z.step+(id-1)*z.stride]
	}
	order := linearOrder(len(z.order), func(i int) uint64 { return uint64(cell(h, z.order[i])) })
	diff := make([]int, len(z.order))
	q := newMergeMax(z.mismatch)
	prev := 0
	var v int64
	for j, pos := range order {
		if j == 0 {
			continue
		}
		id := z.order[pos]
		value := cell(h, id)
		u := h + 1
		if value == v {
			// Stable refinement keeps all predecessors of this row on
			// its left or removes them. In this group the old gap is
			// contained in the larger range, so the mismatch cannot fall.
			u = q.get(prev+1, pos+1)
		}
		diff[j] = u
		prev, v = pos, value
		order[j] = id
		z.update(id, h, value, z.mismatch[pos], u)
	}
	z.order, z.mismatch = order, diff
}

// For each representative, the cost at boundary t is
// [last nonzero >= t] - [first nonzero >= t]. Only last can
// change for a previously represented left endpoint. Each new
// endpoint is handled exactly once over the entire sweep.
func (z *mergeStream) update(id, h int, v int64, old, u int) {
	d := z.leaves
	if old > 0 {
		z.delta[(old-1)*d+z.last[id]]--
	}
	if v != 0 {
		z.last[id] = h
	}
	if u > 0 {
		z.delta[(u-1)*d+z.last[id]]++
	}
	for l := old; l < u; {
		p := max(z.cursor[id], l)
		for z.data[p*z.step+(id-1)*z.stride] == 0 {
			p++
		}
		z.cursor[id] = p
		end := min(u, p+1)
		z.delta[(end-1)*d+p]--
		if l > 0 {
			z.delta[(l-1)*d+p]++
		}
		l = end
	}
}

// Input remains read-only. Only O(d²+r) working words for the
// split search even when all d*r positions have nonzero values.
func (s mergeSource) bestIntervals(limit int) ([]int, int, error) {
	count := 0
	for _, v := range s.data {
		if v == 0 {
			continue
		}
		count++
		if count > limit {
			return nil, 0, ErrMergeLimit
		}
	}
	z := s.stream()
	split, price := solveMergeDP(s.leaves, count, z.delta, z.advance)
	return split, price, nil
}
