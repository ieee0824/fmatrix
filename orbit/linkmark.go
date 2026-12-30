package orbit

// One representative per distinct input row. Its support on any
// signed tree with k links is at least max(low,start-k).
type linkMarkType struct {
	low, start, copies int
}

// See docs/ORBIT_LINKMARK.md. For each type i the mark is valid on
// [0,stop[i]). Two marked types conflict if their lower distance is
// at most two. Only keep starts of conflicts for the current row.
type linkMarks struct {
	rows        []linkMarkType
	stop, first []int
	base, nodes []int
	edges       []int64
}

func newLinkMarks(rows []linkMarkType, n int) *linkMarks {
	s := &linkMarks{
		rows:  rows,
		stop:  make([]int, len(rows)),
		first: make([]int, len(rows)),
		base:  make([]int, n),
		nodes: make([]int, n+1),
		edges: make([]int64, n+1),
	}
	for i, x := range rows {
		s.stop[i] = n
		if x.low <= x.copies {
			s.stop[i] = max(0, x.start-x.copies)
		}
	}
	return s
}

// Process each row i in order, visiting all j before finish(i).
// low and start describe the difference of rows i and j.
func (s *linkMarks) pair(i, j, low, start int) {
	if i == j || s.stop[i] == 0 {
		return
	}
	if j < i {
		s.first[j] = len(s.base)
		if low <= 2 {
			s.first[j] = max(0, start-2)
		}
	}
	if low > 1 {
		return
	}
	x, y := s.rows[i], s.rows[j]
	if y.low <= y.copies && x.low <= y.copies+1 {
		// An anchor j might absorb i at distance one without
		// contributing a spare unit. Stop as soon as all three
		// necessary inequalities can hold together.
		at := max(0, start-1, y.start-y.copies, x.start-1-y.copies)
		s.stop[i] = min(s.stop[i], at)
	}
}

func (s *linkMarks) finish(i int) {
	x := s.rows[i]
	for k := range s.base {
		s.base[k] += min(x.copies, max(x.low, x.start-k))
	}
	end := s.stop[i]
	if end == 0 {
		// pair may have stopped writing first[] for this row.
		return
	}
	s.nodes[0]++
	s.nodes[end]--
	for j, lo := range s.first[:i] {
		if hi := min(end, s.stop[j]); lo < hi {
			s.edges[lo]++
			s.edges[hi]--
		}
	}
}

// Every independent set of marked types contributes a further term
// per vertex. The random-order bound needs only the two prefix sums.
// Finalizes base in place, exactly once.
func (s *linkMarks) terms() []int {
	var vertices, edges int64
	for k := range s.base {
		vertices += int64(s.nodes[k])
		edges += s.edges[k]
		if vertices > 0 {
			s.base[k] += int(1 + (vertices*vertices-1)/(vertices+2*edges))
		}
	}
	return s.base
}

// Optional extra pass. On [low,n], min(copies,f) lies above its
// chord. Round the chord slope DOWN in units of 1/n. The resulting
// integer weights are at most copies, so all linkCurve prices fit
// in m*n. The slope calculation itself uses a wide product.
func (s *linkMarks) strengthen(w *compiler, rep []int) {
	n := w.n
	weights := make([]int, len(s.rows))
	base, shift := 0, 0
	anyWeight := false
	for i, x := range s.rows {
		b := min(x.copies, x.low)
		base += b
		if x.low < n && x.copies > b && x.start > 0 {
			h := int(int64(n) * int64(min(x.copies, n)-b) / int64(n-x.low))
			weights[i] = h
			shift += h * x.low
			anyWeight = anyWeight || h > 0
		}
	}
	if !anyWeight {
		return
	}
	prices := linkCurve(n, func(u, v int) int {
		plus, minus := 0, 0
		for i, h := range weights {
			if h == 0 {
				continue
			}
			x, y := w.at(rep[i], u), w.at(rep[i], v)
			if x != y {
				plus += h
			}
			if -x != y {
				minus += h
			}
		}
		// Choose one sign for the entire edge.
		if w.opt.NoSigns || u == 0 {
			return plus
		}
		return min(plus, minus)
	}).price
	for k, price := range prices {
		if price < shift {
			panic("orbit: weighted support below coordinate bound")
		}
		s.base[k] = max(s.base[k], base+(price-shift+n-1)/n)
	}
}
