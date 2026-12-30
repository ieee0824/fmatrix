package orbit

// TwinOptions governs the unrestricted two-tree search. Bands is
// the number of upper endpoints sampled on each opposite axis.
// One is the cheapest, two (default) distinguishes no transfer from
// some, at least max(m,n) uses every endpoint. Rounds bounds the
// number of alternating pairs of exact minimizations per start.
// Zero selects one such pair.
type TwinOptions struct {
	Bands  int
	Rounds int
}

type twinSearch struct {
	a           []int64
	m, n        int
	r, c        twinCost
	best, lower int
	brow, bcol  twinShape
	rounds      int
}

func (s *twinSearch) consider(r, c twinShape) int {
	p := 2*twinTerms(s.a, s.m, s.n, r, c) + r.links() + c.links()
	if p < s.best {
		s.best = p
		s.brow = r
		s.bcol = c
	}
	return p
}

// Neither best response can increase the price. At a tie keep
// the cheapest observed witness, but allow one full pair of
// changes to escape a flat direction before stopping.
func (s *twinSearch) refine(r, c twinShape, rowFirst bool) {
	old := s.consider(r, c)
	for range s.rounds {
		if s.best == s.lower {
			return
		}
		if rowFirst {
			r = s.r.exact(c)
			c = s.c.exact(r)
		} else {
			c = s.c.exact(r)
			r = s.r.exact(c)
		}
		next := s.consider(r, c)
		if next >= old {
			return
		}
		old = next
	}
}

// CompileTwin returns an exact product and a certificate on its
// arithmetic price. Search is heuristic if Lower is strictly less
// than the sum of Operations. It tries the two quadratic recognizers
// first, then projected and direct starts in both orders. Without
// group offsets the result is no more expensive in arithmetic than
// the best single exact signed tree on either side.
func CompileTwin(a []int64, m, n int, opt TwinOptions) (*TwinPlan, error) {
	if !valid(m, n) || len(a) != m*n || opt.Bands < 0 || opt.Rounds < 0 || opt.Rounds > maxElements {
		return nil, ErrShape
	}
	if opt.Bands == 0 {
		opt.Bands = 2
	}
	if opt.Rounds == 0 {
		opt.Rounds = 1
	}
	if p, ok, err := RecognizeTwin(a, m, n); ok || err != nil {
		return p, err
	}
	if p, ok, err := RecognizeTwinForest(a, m, n); ok || err != nil {
		return p, err
	}
	w, r, c := twinAxes(a, m, n)
	rs, cs := twinStar(m), twinStar(n)
	s := twinSearch{
		a: a, m: m, n: n, r: twinCost{a, m, n, n, 1, w}, c: twinCost{a, n, m, 1, n, w},
		rounds: opt.Rounds, best: 2*m*n + 1,
	}
	rows, cols := s.r.bands(opt.Bands), s.c.bands(opt.Bands)
	span := twinConnected(a, n, &r, &c) - max(len(r.rep), len(c.rep))
	lower, ri, ci, rt, ct := twinBandBest(rows, cols, r.bound, c.bound, span)
	s.lower = lower
	r0 := s.r.project(rows[ri].curve, rt, rows[ri].through)
	c0 := s.c.project(cols[ci].curve, ct, cols[ci].through)
	s.refine(r0, c0, true)
	s.refine(r0, c0, false)
	s.refine(rs, cs, true)
	s.refine(rs, cs, false)
	return twinMaterialize(a, m, n, s.brow, s.bcol, lower), nil
}
