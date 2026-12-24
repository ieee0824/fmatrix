package rowspan

// Double represents zero, one or two dense ranges in increasing order.
// A missing range has both fields zero. Lengths are multiples of eight.
// The payload and cost use a single exception stream. They include 4
// bytes and 10 cost units for a second range, if present.
type Double struct {
	Start, Length, Second, Length2 int
	Exceptions, Payload, Cost      int
}

// A frontier entry with its first range closed. Before the second
// closes, blocks is Length/8 - floor(Second/8) and outside is the
// number of exceptions before Second. At closure we add floor(end/8)
// to blocks and subtract P(end) from outside, leaving minus the number
// of occupied slots covered. A zero length denotes an unused entry.
type twoPath struct {
	first, length, second int
	blocks, outside       int
}

// TwoScan extends Scan to at most two nonoverlapping intervals.
// See docs/TWO_RANGE_THEORY.md for the state dominance argument.
type TwoScan struct {
	one      Scan
	open     [8][4]twoPath
	closed   [4]twoPath
	complete [8]twoPath
}

// Start initializes or reuses the scan, with the same limits as Scan.
func (s *TwoScan) Start(width, alignment int, objective Objective) error {
	s.open = [8][4]twoPath{}
	s.closed = [4]twoPath{}
	s.complete = [8]twoPath{}
	return s.one.Start(width, alignment, objective)
}

// Add consumes the next occupied slot in strictly increasing order.
func (s *TwoScan) Add(slot int) error {
	a := &s.one
	if slot < 0 || slot <= a.last || slot >= a.width {
		a.width = 0
		return ErrInput
	}
	base := slot &^ (a.step - 1)
	if a.count == 0 {
		a.first = base
	}
	if a.next <= base {
		s.gap(a.next, base)
		a.next = base + a.step
	}
	a.last = slot
	a.count++
	return nil
}

// AddRun consumes every slot of [start,end) in constant time. Within
// a full run, an inner end and start could be joined for strictly less
// cost, so it suffices to keep at most eight cuts from either edge.
func (s *TwoScan) AddRun(start, end int) error {
	a := &s.one
	if start < 0 || start <= a.last || start >= end || end > a.width {
		a.width = 0
		return ErrInput
	}
	if end-start <= 16 {
		for j := start; j < end; j++ {
			_ = s.Add(j)
		}
		return nil
	}
	if start&(a.step-1) != 0 {
		_ = s.Add(start)
		start++
	}
	stop := end &^ (a.step - 1)
	if a.count == 0 {
		a.first = start
	}
	s.gap(a.next, start)
	before := a.count
	for j := start + a.step; j < start+8; j += a.step {
		a.count = before + j - start
		s.cut(j, j)
	}
	for j := stop - 8 + a.step; j < stop; j += a.step {
		a.count = before + j - start
		s.cut(j, j)
	}
	a.count = before + stop - start
	a.next, a.last = stop, stop-1
	if stop < end {
		return s.Add(stop)
	}
	return nil
}

// All cuts of this gap have the same prefix count. Process the union of
// the first and last cut of every residue in ascending order: an early
// end of the first range can feed a later start of the second one.
func (s *TwoScan) gap(lo, hi int) {
	step := s.one.step
	for x := lo; x <= hi && x < lo+8; x += step {
		s.cut(x, lo)
	}
	for x := max(lo+8, hi-8+step); x <= hi; x += step {
		s.cut(x, lo)
	}
}

// The two states have congruent outside counts modulo four, so the
// unknown terminal remainder never enters this comparison.
func (s *TwoScan) offer(dst *twoPath, p twoPath) {
	if dst.length != 0 {
		d, e := p.blocks-dst.blocks, p.outside-dst.outside
		tie := d
		if tie == 0 {
			tie = p.first - dst.first
		}
		if tie == 0 {
			tie = p.length - dst.length
		}
		if tie == 0 {
			tie = p.second - dst.second
		}
		if !s.one.better(16*d+4*e, 54*d+38*(e/4), tie) {
			return
		}
	}
	*dst = p
}

func (s *TwoScan) cut(x, lastEnd int) {
	a := &s.one
	r, g, p := x&7, x/8, a.count
	front := &s.open[r]
	for i := range front {
		v := front[i]
		if v.length != 0 {
			v.blocks += g
			v.outside -= p
			s.offer(&s.closed[v.outside&3], v)
		}
	}
	// Close the first range at x before opening a second one there.
	a.observe(x, x)
	if p == 0 {
		return
	}
	for i := range a.best {
		v := a.best[i]
		if v.covered != 0 {
			u := p - v.covered
			s.offer(&front[u&3], twoPath{v.start, v.length, x, v.length/8 - g, u})
		}
	}
	// U=0 and U=4 share a residue but only the former can finish
	// without paying the mixed charge. Keep the shortest complete
	// prefix ending no later than x, even if absent from a.best.
	length := (lastEnd - a.first + 7) &^ 7
	start := max(0, lastEnd-length)
	if start+length <= x {
		s.offer(&s.complete[r], twoPath{start, length, x, length/8 - g, 0})
	}
}

func singleChoice(q Choice) Double {
	return Double{q.Start, q.Length, 0, 0, q.Exceptions, q.Payload, q.Cost}
}

func (p twoPath) score(total int) Double {
	n := 8 * p.blocks
	q := price(p.first, n, total+p.outside)
	return Double{p.first, p.length, p.second, n - p.length, q.Exceptions, q.Payload + 4, q.Cost + 10}
}

func (s *TwoScan) prefer(a, b Double) bool {
	// a is always a two-interval candidate. Prefer fewer on a tie.
	tie := 1
	if b.Length2 != 0 {
		tie = a.Length + a.Length2 - b.Length - b.Length2
		if tie == 0 {
			tie = a.Start - b.Start
		}
		if tie == 0 {
			tie = a.Length - b.Length
		}
		if tie == 0 {
			tie = a.Second - b.Second
		}
	}
	return s.one.better(a.Payload-b.Payload, a.Cost-b.Cost, tie)
}

// Finish returns the exact optimum, breaking ties by fewer intervals,
// shorter total length, first start, first length, then second start.
func (s *TwoScan) Finish() (Double, error) {
	a := &s.one
	if a.width == 0 {
		return Double{}, ErrInput
	}
	end := (a.width + 7) &^ 7
	a.width = 0
	if a.count == 0 {
		return Double{}, nil
	}
	// No second range starting in the final empty suffix can help.
	// Close full covers before processing those irrelevant starts.
	var full twoPath
	for h := a.next; h <= end && h < a.next+8; h += a.step {
		v := s.complete[h&7]
		if v.length != 0 {
			v.blocks += h / 8
			v.outside -= a.count
			s.offer(&full, v)
		}
	}
	s.gap(a.next, end)
	best := singleChoice(a.choose())
	for _, v := range s.closed {
		if v.length != 0 {
			if q := v.score(a.count); s.prefer(q, best) {
				best = q
			}
		}
	}
	if full.length != 0 {
		if q := full.score(a.count); s.prefer(q, best) {
			best = q
		}
	}
	return best, nil
}

// SelectTwo is the slice equivalent of Start, repeated Add and Finish.
func SelectTwo(width, alignment int, slots []int, objective Objective) (Double, error) {
	var s TwoScan
	if err := s.Start(width, alignment, objective); err != nil {
		return Double{}, err
	}
	for _, x := range slots {
		if err := s.Add(x); err != nil {
			return Double{}, err
		}
	}
	return s.Finish()
}
