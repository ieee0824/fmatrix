package mixedrank

// Majorize around one mask. For vectors in the current span we use
// the cap at its rank t. Each outside vector costs at most dim+s-t,
// where s is the number of all candidates in this span. Indeed the
// nullity of any subset inside is at most s-t. Add an independent
// extension first, then any remaining dependent vectors.
func (s side) tangent(tar *tariff, mask []bool) {
	v := make([]uint16, s.dim)
	inside := make([]bool, s.other)
	for i := range s.count {
		u, t := i/s.span, i%s.span
		var b basis
		for j := range s.other {
			e := s.block(u, j)
			if mask[e] != s.row {
				continue
			}
			s.get(e, t, v)
			if at := b.reduce(v, nil); at >= 0 {
				b = b.insert(v, nil, at, j)
			}
		}
		shared := 0
		for j := range s.other {
			e := s.block(u, j)
			in := mask[e] == s.row
			if !in {
				s.get(e, t, v)
				in = b.reduce(v, nil) < 0
			}
			inside[j] = in
			if in {
				shared++
			}
		}
		r := len(b)
		gate := tar.setup(s.row, s.dim, r)
		for j, in := range inside {
			e := s.block(u, j)
			if in {
				tar.add(s.row, e, gate, s.dim, r)
			} else {
				tar.fixed(s.row, e, s.dim+shared-r)
			}
		}
	}
}

// A trial mask is scored from the actual vectors. Do not infer its
// cost from the relaxation.
func (g grid) score(mask []bool) (rank, cost int) {
	for _, row := range []bool{true, false} {
		s := g.side(row)
		v := make([]uint16, s.dim)
		for i := range s.count {
			u, t := i/s.span, i%s.span
			var b basis
			d := 0
			for j := range s.other {
				e := s.block(u, j)
				if mask[e] != row {
					continue
				}
				d++
				s.get(e, t, v)
				if at := b.reduce(v, nil); at >= 0 {
					b = b.insert(v, nil, at, j)
				}
			}

			r := len(b)
			rank += r
			cost += r * (s.dim + d - r)
		}
	}
	return
}

// PriceReport concerns the dense pivot count over the field. The
// component cut certifies a lower bound. Its value is recomputed
// from the input, not trusted as part of a user-supplied split.
type PriceReport struct {
	StartRank, StartCost      int
	ComponentLower, FullUpper int
	Rank, Cost, Lower         int
	Rounds, Improvements      int
}

func (p PriceReport) Optimal() bool { return p.Cost == p.Lower }

// Optimize starts with any supported assignment, compares both cut
// proposals against it, then runs at most rounds tight majorizations.
// It never increases pivot cost. It can increase the local rank sum.
// The input is an ordinary prime-field matrix, not projected internally.
func Optimize(a []uint16, d Shape, initial Options, rounds int) (Split, PriceReport, error) {
	if rounds < 0 {
		return Split{}, PriceReport{}, ErrOptions
	}
	s, _, err := Assign(a, d, initial)
	if err != nil {
		return Split{}, PriceReport{}, err
	}
	g := grid{d, a, d.Rows / d.Height, d.Cols / d.Width}
	rank, cost := g.score(s.ByRow)
	report := PriceReport{StartRank: rank, StartCost: cost, Rank: rank, Cost: cost, Lower: g.lower(s.Witness)}
	n := len(s.ByRow)
	low, up := newTariff(n), newTariff(n)
	for _, row := range []bool{true, false} {
		g.side(row).profile(&low, &up)
	}
	x, lb := low.solve()
	y, ub := up.solve()
	report.ComponentLower = lb
	report.FullUpper = ub
	report.Lower = max(report.Lower, lb)
	keep := func(mask []bool) bool {
		r, c := g.score(mask)
		if c < report.Cost || c == report.Cost && r < report.Rank {
			report.Cost, report.Rank = c, r
			s.ByRow = mask
			return true
		}
		return false
	}
	keep(x)
	if !report.Optimal() {
		keep(y)
	}

	for range rounds {
		if report.Optimal() {
			break
		}
		t := newTariff(n)
		for _, row := range []bool{true, false} {
			g.side(row).tangent(&t, s.ByRow)
		}
		mask, value := t.solve()
		original := report.Cost
		report.Rounds++
		if value > original {
			return Split{}, PriceReport{}, ErrSplit
		}
		r, c := g.score(mask)
		if c > value {
			return Split{}, PriceReport{}, ErrSplit
		}
		if c == original {
			break
		}
		s.ByRow = mask
		report.Cost, report.Rank = c, r
		report.Improvements++
	}
	// Any valid witness works for any mask on the same shape.
	// Try the new pivots as well, retaining the two bounds separately.
	next, _ := g.certify(s.ByRow)
	if len(next.Witness) > len(s.Witness) {
		s.Witness = next.Witness
	}
	report.Lower = max(report.Lower, g.lower(next.Witness))
	if report.Lower > report.Cost || report.Cost > report.FullUpper {
		return Split{}, PriceReport{}, ErrSplit
	}
	return s, report, nil
}
