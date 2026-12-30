package orbit

// Sparse search takes the same dense input as Exact. The single-column
// mode is a change of coordinates, not a constraint on pairwise shifts.
type sparsePart struct {
	center            int64
	col, group, count int32
	// Light: start of count consecutive entries in terms.
	// Heavy: -1 until indexed, then -2 minus histogram index.
	ref  int32
	next int32 // one-based link in the group's light or heavy list
}

type sparseTerm struct {
	row, part, next int32 // row and part zero-based, next one-based
}

type sparseHeads struct{ light, heavy int32 }

type sparseGraph struct {
	w       *compiler
	parts   []sparsePart
	terms   []sparseTerm // only the light occurrences
	cuts    []int        // column v has parts[cuts[v]:cuts[v+1]]
	rowHead []int32
	groups  []sparseHeads
	hist    []sparseHistogram
}

func (s *sparseGraph) term(i int) {
	s.terms = append(s.terms, sparseTerm{int32(i), int32(len(s.parts)), s.rowHead[i]})
	s.rowHead[i] = int32(len(s.terms))
}

func (s *sparseGraph) part(p sparsePart) {
	head := &s.groups[p.group].light
	if p.ref < 0 {
		head = &s.groups[p.group].heavy
	}
	p.next = *head
	s.parts = append(s.parts, p)
	*head = int32(len(s.parts))
}

// Charge the edges from zero. For Arithmetic there is an extra zero
// observation per group, just as in compiler.mode.
func (s *sparseGraph) index(w *compiler) []int {
	s.w = w
	s.cuts = make([]int, w.n+2)
	s.rowHead = make([]int32, w.height())
	s.groups = make([]sparseHeads, max(w.g, 1))
	root := make([]int, w.n+1)
	for v := 1; v <= w.n; v++ {
		s.cuts[v] = len(s.parts)
		k := 0
		if w.g == 0 {
			start := len(s.terms)
			for i := range w.m {
				if w.a[i*w.n+v-1] != 0 {
					s.term(i)
				}
			}
			k = len(s.terms) - start
			if k != 0 {
				s.part(sparsePart{col: int32(v), count: int32(k), ref: int32(start)})
			}
		}
		for a := range w.g {
			rows := w.rows[w.ends[a]:w.ends[a+1]]
			center, count := w.mode(rows, 0, v, 1)
			if count == 0 {
				continue
			}
			k += count
			p := sparsePart{col: int32(v), group: int32(a), count: int32(count), ref: -1, center: center}
			size := len(rows)
			if w.opt.Objective == Arithmetic {
				size++
			}
			if 4*count <= size {
				p.ref = int32(len(s.terms))
				for _, base := range rows {
					if w.a[base+v-1] != center {
						s.term(base / w.n)
					}
				}
				if w.opt.Objective == Arithmetic && center != 0 {
					s.term(w.m + a)
				}
			}
			s.part(p)
		}
		root[v] = w.charge(0, v, k)
	}
	s.cuts[w.n+1] = len(s.parts)
	return root
}

func (s *sparseGraph) value(i int32, p *sparsePart) int64 {
	return s.w.at(int(i)*s.w.n, int(p.col)) - p.center
}

// A group's gain at a fixed sign is k_u + k_v minus its distance.
// The sign is chosen just once, after accumulating ALL group gains.
type sparseGain struct{ at, plus, minus int }

type sparseFrontier struct {
	q       sparseQueue
	gain    []sparseGain
	touched []int
}

func (f *sparseFrontier) add(u, v, plus, minus int) {
	t := &f.gain[v]
	if t.at != u {
		f.touched = append(f.touched, v)
		*t = sparseGain{at: u}
	}
	t.plus += plus
	t.minus += minus
}

// On a light-light pair, zero is a mode because at least half the
// observations are both zero. No-shift columns always use this path.
func (s *sparseGraph) light(u int, p *sparsePart, f *sparseFrontier) {
	for _, t := range s.terms[p.ref : p.ref+p.count] {
		x := s.value(t.row, p)
		for ptr := s.rowHead[t.row]; ptr != 0; {
			other := s.terms[ptr-1]
			ptr = other.next
			q := &s.parts[other.part]
			v := int(q.col)
			if f.q.nodes[v].cost < 0 {
				continue
			}
			y := s.value(t.row, q)
			pos, neg := 1, 1
			if x == y {
				pos++
			}
			if -x == y {
				neg++
			}
			f.add(u, v, pos, neg)
		}
	}
}

// Iterate group partners when at least one side is heavy. The light
// occurrence lists deliberately do not contain the heavy columns.
func (s *sparseGraph) partners(u int, p *sparsePart, ptr int32, f *sparseFrontier) {
	for ptr != 0 {
		q := &s.parts[ptr-1]
		ptr = q.next
		v := int(q.col)
		if f.q.nodes[v].cost < 0 {
			continue
		}
		plus, minus := s.heavyGain(p, q)
		f.add(u, v, plus, minus)
	}
}

func (s *sparseGraph) gather(u int, f *sparseFrontier) {
	f.touched = f.touched[:0]
	for j := s.cuts[u]; j < s.cuts[u+1]; j++ {
		p := &s.parts[j]
		g := s.groups[p.group]
		if p.ref >= 0 {
			s.light(u, p, f)
		} else {
			s.partners(u, p, g.light, f)
		}
		s.partners(u, p, g.heavy, f)
	}
}

// sparseTree is exact for both objectives. Visits count the n root
// edges and distinct unordered nonroot pairs whose cost we evaluate.
// An untouched pair costs at least as much as going directly from
// zero to its exterior endpoint, and cannot relax that endpoint.
func (w *compiler) sparseTree() []edge {
	var s sparseGraph
	root := s.index(w)
	w.visits += uint64(w.n)
	f := sparseFrontier{gain: make([]sparseGain, w.n+1)}
	f.q.init(root)
	tree := make([]edge, 0, w.n)
	for len(tree) < w.n {
		e := f.q.pop()
		tree = append(tree, e)
		if len(tree) == w.n {
			break
		}
		u := e.v
		s.gather(u, &f)
		w.visits += uint64(len(f.touched))
		for _, v := range f.touched {
			g := f.gain[v]
			best := g.plus
			if !w.opt.NoSigns {
				best = max(best, g.minus)
			}
			// root[] holds charged costs, not distances.
			cost := root[u] + root[v] - best
			if w.opt.Objective == Arithmetic {
				cost = root[u] + root[v] - 2*best + 1
			}
			if cost < f.q.nodes[v].cost {
				f.q.decrease(v, u, cost)
			}
		}
	}
	return tree
}
