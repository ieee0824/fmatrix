package mixedrank

// Mode selects an assignment strategy. Only Exact minimizes the sum
// of local ranks unconditionally. This need not minimize multiplies.
type Mode uint8

const (
	Greedy  Mode = iota // certify rank within twice the minimum
	Probe               // find dependencies at the first fixed column
	Exact               // augment until the rank lower and upper bounds meet
	Limited             // stop the exchange search at a prescribed depth
	RowsOnly
	ColsOnly
)

type Options struct {
	Mode Mode
	// Depth must be positive for Limited. A depth of k guarantees a
	// rank sum <= (1+1/k) times the lower bound upon successful search.
	Depth int
}
type Search struct {
	Initial, Augments, Layers int
	// RankCeiling is an upper bound on the rank of the returned split.
	// It may be weaker than the rank computed from the actual factors.
	RankCeiling int
}

func (g grid) greedy() Split {
	s := Split{ByRow: make([]bool, g.nr*g.nc)}
	l, r := g.side(true).cache(false), g.side(false).cache(false)
	for e := range s.ByRow {
		p, q := 0, 0
		for {
			u, v := -1, -1
			for q < g.Width {
				u = l.test(e, q)
				if u >= 0 {
					break
				}
				q++
			}
			if q == g.Width {
				s.ByRow[e] = true
				break
			}
			for p < g.Height {
				v = r.test(e, p)
				if v >= 0 {
					break
				}
				p++
			}
			if p == g.Height {
				break
			}
			l.add(e, q, u, len(s.Witness))
			r.add(e, p, v, len(s.Witness))
			s.Witness = append(s.Witness, Pair{e, p, q})
			p++
			q++
		}
	}
	return s
}

// At one coordinate q=0 per block row, mark all the vectors in
// the union of circuits. Each non-pivot and the pivots that occur
// with nonzero coefficient in its representation form a dependency.
// This test only proposes a mask. The full factorization is checked.
func (g grid) probe() []bool {
	mask := make([]bool, g.nr*g.nc)
	s := g.side(true)
	v, c := make([]uint16, s.dim), make([]uint16, s.dim)
	for i := range g.nr {
		var b basis
		for j := range g.nc {
			e := s.block(i, j)
			s.get(e, 0, v)
			if at := b.reduce(v, c); at >= 0 {
				b = b.insert(v, c, at, e)
				continue
			}
			mask[e] = true
			for k, p := range b {
				if c[k] != 0 {
					mask[p.id] = true
				}
			}
		}
	}
	return mask
}

// For any proposed split, match each of its pivot vectors to a
// fixed diagonal partner. If no pair is rejected, this independently
// proves the optimum. A partial witness remains a valid lower bound.
func (g grid) certify(mask []bool) (Split, int) {
	out := Split{ByRow: mask}
	rank := 0
	l, r := g.side(true).cache(false), g.side(false).cache(false)
	for _, row := range []bool{true, false} {
		a := g.side(row).cache(false)
		for e, byRow := range mask {
			if byRow != row {
				continue
			}
			for t := range a.span {
				at := a.test(e, t)
				if at < 0 {
					continue
				}
				a.add(e, t, at, rank)
				rank++
				pair := a.ticket(e, t)
				u, v := l.test(e, pair.Q), r.test(e, pair.P)
				if u < 0 || v < 0 {
					continue
				}
				l.add(e, pair.Q, u, len(out.Witness))
				r.add(e, pair.P, v, len(out.Witness))
				out.Witness = append(out.Witness, pair)
			}
		}
	}
	return out, rank
}

// Assign considers the given shape only. No input permutation or
// hidden structure is supplied, and no right-hand input is used.
func Assign(a []uint16, shape Shape, opt Options) (Split, Search, error) {
	g, err := field(a, shape)
	if err != nil {
		return Split{}, Search{}, err
	}
	if opt.Mode > ColsOnly || opt.Depth < 0 || opt.Mode == Limited && opt.Depth == 0 || opt.Mode != Limited && opt.Depth != 0 {
		return Split{}, Search{}, ErrOptions
	}
	return g.assign(opt)
}

func (g grid) assign(opt Options) (Split, Search, error) {
	switch opt.Mode {
	case RowsOnly, ColsOnly, Probe:
		var mask []bool
		if opt.Mode == Probe {
			mask = g.probe()
		} else {
			mask = make([]bool, g.nr*g.nc)
			for e := range mask {
				mask[e] = opt.Mode == RowsOnly
			}
		}
		s, h := g.certify(mask)
		return s, Search{Initial: len(s.Witness), RankCeiling: h}, nil
	}

	s := g.greedy()
	h := len(s.Witness)
	search := Search{Initial: h, RankCeiling: 2 * h}
	if opt.Mode == Greedy {
		return s, search, nil
	}
	for {
		step, ok := g.exchange(s.Witness, opt.Depth)
		if !ok {
			return Split{}, Search{}, ErrSplit
		}
		search.Layers = max(search.Layers, step.layers)
		if step.mask != nil {
			search.RankCeiling = step.bound
			s.ByRow = step.mask
			return s, search, nil
		}
		search.Augments++
		s.Witness = step.next
	}
}
