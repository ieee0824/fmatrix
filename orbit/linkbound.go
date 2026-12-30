package orbit

// LinkBound gives lower bounds on the Arithmetic price over ALL row
// partitions for an exact number of nonroot edges. The separate
// relaxations need not be attained by the same signed tree.
type LinkBound struct {
	// EdgeTerms minimizes the number of terms if the row partition
	// can be chosen separately on every edge.
	EdgeTerms int
	// PlainTerms minimizes the total support of the signed edge
	// differences before allowing any group shifts.
	PlainTerms int
	// RowLower includes root information and ignores the constraint
	// that different rows must use the same column tree.
	RowLower int
	// UnmarkedLower combines RowLower with the PlainTerms correction
	// before rounding and also accounts for EdgeTerms. This is the
	// bound returned as Lower before the row-type test was added.
	UnmarkedLower int
	// MarkLower charges distinct row types and the extra terms certified
	// by their neighborhoods. It includes the nonroot updates.
	MarkLower int
	// Lower is the stronger of UnmarkedLower and MarkLower.
	Lower int
}

// LinkBounds returns n records, indexed by the number of nonroot
// links. The least Lower in this result is a universal lower bound.
// With u distinct rows the time is O(m*n*n+u*u*n), and the
// auxiliary space is O(m+n). No row or column distance table is kept.
func LinkBounds(a []int64, m, n int, noSigns bool) ([]LinkBound, error) {
	return linkBounds(a, m, n, noSigns, false)
}

// LinkBoundsWeighted additionally minimizes a weighted row support
// over all signed trees for each link count. It may improve MarkLower
// and Lower, at a cost of up to one more O(u*n*n) tree computation.
// The other fields are unchanged. With n or more copies of each
// nonzero row type, Lower is exact for every link count.
func LinkBoundsWeighted(a []int64, m, n int, noSigns bool) ([]LinkBound, error) {
	return linkBounds(a, m, n, noSigns, true)
}

func linkBounds(a []int64, m, n int, noSigns, weighted bool) ([]LinkBound, error) {
	w, err := prepare(a, m, n, nil, 0, Options{Search: Exact, NoSigns: noSigns})
	if err != nil {
		return nil, err
	}
	independent := linkCurve(n, func(u, v int) int {
		best := w.groupEdgeCost(u, v, 1)
		if !noSigns && u != 0 {
			best = min(best, w.groupEdgeCost(u, v, -1))
		}
		return best
	}).price
	total := linkCurve(n, func(u, v int) int { return w.distance(u, v, true) }).price
	labels, num, _ := w.groupTypes()
	types := make([]linkMarkType, num)
	rep := make([]int, num)
	for i, id := range labels {
		types[id].copies++
		rep[id] = i * n
	}
	sweep := newRadiusSweep(num, n)
	store := symbolCounter(n)
	for t, base := range rep {
		x := a[base : base+n]
		types[t].low = store.symbols(x, nil, noSigns)
		types[t].start = rowCount(x, nil)
	}
	marks := newLinkMarks(types, n)
	sum := make([]int64, n)
	minimum := make([]int, n)
	for t, base := range rep {
		sweep.reset()
		x := a[base : base+n]
		for j, second := range rep {
			y := a[second : second+n]
			low, start := store.symbols(x, y, noSigns), rowCount(x, y)
			sweep.add(j, low, start, types[j].copies)
			marks.pair(t, j, low, start)
		}
		sweep.accumulate(types[t].low, types[t].start, types[t].copies, sum, minimum)
		marks.finish(t)
	}
	if weighted {
		marks.strengthen(w, rep)
	}
	marked := marks.terms()
	out := make([]LinkBound, n)
	for k := range n {
		spare := total[k] - minimum[k]
		if spare < 0 {
			panic("orbit: support below coordinate bound")
		}
		plus := int64(2*spare) * radiusUnit / int64(m)
		plainLower := k + max(2*independent[k], roundBound(sum[k]+plus))
		markLower := k + 2*marked[k]
		out[k] = LinkBound{EdgeTerms: independent[k], PlainTerms: total[k],
			RowLower:      k + roundBound(sum[k]),
			UnmarkedLower: plainLower, MarkLower: markLower,
			Lower: max(plainLower, markLower),
		}
	}
	return out, nil
}

func rowCount(x, y []int64) int {
	k := 0
	for i, z := range x {
		if y != nil {
			z -= y[i]
		}
		if z != 0 {
			k++
		}
	}
	return k
}

const radiusUnit int64 = 1 << 30

// Every residual or shift contributes two operations. The links
// are charged separately, so round this lower bound to an even cost.
func roundBound(x int64) int { return 2 * int((x+2*radiusUnit-1)/(2*radiusUnit)) }

// One distance is max(floor,start-links) with a positive integral
// multiplicity. It is moving until it reaches the floor. Change
// events are linked by the number of links at which this occurs.
type radiusEvent struct{ start, count, next int }
type radiusSweep struct {
	events               []radiusEvent
	heads, fixed, moving []int
	sum, count, active   int
}

func newRadiusSweep(m, n int) *radiusSweep {
	return &radiusSweep{events: make([]radiusEvent, m),
		heads: make([]int, n+1), fixed: make([]int, n+1), moving: make([]int, n+1)}
}
func (s *radiusSweep) reset() {
	clear(s.heads)
	clear(s.fixed)
	clear(s.moving)
	s.sum, s.count, s.active = 0, 0, 0
}
func (s *radiusSweep) add(index, low, start, mult int) {
	at := start - low
	s.events[index] = radiusEvent{start, mult, s.heads[at]}
	s.heads[at] = index + 1
	s.moving[start] += mult
	s.sum += mult * start
	s.count += mult
	s.active += mult
}
func (s *radiusSweep) at(bins []int, i int) int {
	if i >= len(bins) {
		return 0
	}
	return bins[i]
}

// The exact radius r solves sum_j (r-d_j)_+ = 2f. Track q=floor(r).
// The integer part can only decrease. Entries with d_j=q stay in
// the active set, so it always contains the row itself.
func (s *radiusSweep) accumulate(low, start, mult int, radii []int64, minimum []int) {
	q := 2 * len(radii)
	for k := range radii {
		if k > 0 {
			// All moving active entries decreased by one. Some outside
			// entries may just have reached the current integer cutoff.
			s.sum -= s.active
			take := s.at(s.moving, q+k)
			s.active += take
			s.count += take
			s.sum += q * take
		}
		for i := s.heads[k]; i != 0; {
			event := s.events[i-1]
			v := event.start - k
			s.moving[event.start] -= event.count
			s.fixed[v] += event.count
			if v <= q {
				s.active -= event.count
			}
			i = event.next
		}
		f := max(low, start-k)
		for q*s.count-s.sum > 2*f {
			leave := s.at(s.moving, q+k)
			s.active -= leave
			count := leave + s.at(s.fixed, q)
			s.count -= count
			s.sum -= q * count
			q--
		}
		// A 30-bit fixed-point FLOOR keeps every lower bound safe.
		numerator := int64(2*f+s.sum) * radiusUnit
		radii[k] += int64(mult) * (numerator / int64(s.count))
		minimum[k] += f * mult
	}
}
