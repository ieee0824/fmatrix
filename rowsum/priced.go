package rowsum

import (
	"errors"
	"math"
)

// ErrPrice means a zero addition charge or a negative search budget.
var ErrPrice = errors.New("rowsum: invalid prices or search budget")

// PricedOptions controls a second planning pass. The standard plan
// and the independent row plan are always considered. Budget pays
// for additional structural and dynamic searches, not multiplication.
// A zero budget disables the second pass. Each exponential solver
// may spend at most 2^20 steps per component even when the total
// budget is larger. Exhaustion yields a valid plan and a lower bound.
type PricedOptions struct {
	Base   Options
	Prices Prices
	Budget int64
}

// PricedStats keeps the original addition planner's statistics separate
// from those of the returned program. Cost and Bound are in the exact
// integer units of Prices. Neither includes the fixed cost of the outputs.
type PricedStats struct {
	Base                                  Stats
	Additions, Shared                     int
	Cost, Bound                           uint64
	Work                                  int64
	Parts, Laminar, ExactDP, Expanded, LP int
	Frontier, PeakStates                  int
	States, Choices                       int64
	BitDP, LiveWords                      int
	WordStates                            int64
	// TiesCertified certifies minimum Shared among cost minimizers.
	TiesCertified bool
	Rejected      int // internal witnesses rejected by the consistency check
}

// Optimal certifies only the weighted objective in the disjoint model.
func (s PricedStats) Optimal() bool { return s.Cost == s.Bound }

type priceCandidate struct {
	program circuit
	actual  counts
	bound   uint64
	ties    bool
}

func (p Prices) choose(a, b priceCandidate) priceCandidate {
	lower := max(a.bound, b.bound)
	if p.less(b.actual, a.actual) || b.actual == a.actual && b.ties {
		a = b
	}
	a.bound = lower
	return a
}

// Any saving requires at least one retained sum. Without one the
// only possible cost is that of independent output trees.
func (p Prices) lower(direct, lower int) uint64 {
	return min(p.total(counts{adds: direct}), p.total(counts{adds: lower, kept: 1}))
}

func individual(g relation) circuit {
	r := start(g.rows, g.cols)
	for _, e := range g.edges {
		r.out[e.row] = r.add(r.out[e.row], id(1+e.col))
	}
	return r
}

type pricePlanner struct {
	price Prices
	left  int64
	s     *PricedStats
	w     demandWork
	bits  bitWork
}

// The laminar flag requires the complete intersection construction,
// not just equality with some lower bound on addition count.
func (b *pricePlanner) improve(c circuit, laminar bool, direct int) priceCandidate {
	p := b.price
	v := tally(c)
	out := priceCandidate{program: c, actual: v, bound: p.lower(direct, c.lower)}
	unit, keep := uint64(p.Add), uint64(p.Shared)
	if keep < unit {
		if laminar {
			out.bound = p.total(v)
			out.ties = true
		}
		return out
	}
	upper := v.kept
	picked := 0
	if v.kept > 0 && charge(&b.left, int64(len(c.sums))+int64(c.inputs)+int64(len(c.out))) {
		g, key := binaryLinks(c)
		take, n, limit, lp := independentLinks(g, &b.left)
		if lp {
			b.s.LP++
		}
		picked, upper = n, limit
		if n > 0 {
			out.program = expandBinary(c, key, take)
			out.actual = counts{v.adds + n, v.kept - n}
			b.s.Expanded += n
		}
	}
	if laminar {
		// Extrapolate no farther than two. Raising the price cannot
		// reduce the optimum, so this is also a lower bound beyond it.
		price := min(keep, 2*unit)
		out.bound = max(out.bound, unit*uint64(v.adds+upper)+price*uint64(v.kept-upper))
		out.ties = picked == upper && keep < 2*unit
	}
	return out
}

// The setup cost of full subset enumeration is exponential in the
// largest support, not the number of columns. Try the narrower side.
func maxTerms(r neighbours) int {
	n := 0
	for i := 0; i < len(r.offset)-1; i++ {
		n = max(n, len(r.at(i)))
	}
	return n
}

// Only attach the cost certificate to an actual witness. The reverse
// problem has all g.cols outputs active; converting it back changes
// additions by g.cols - active and preserves the number of shared sums.
func (b *pricePlanner) witness(c circuit, target counts, rev bool, active int) (priceCandidate, bool) {
	valid := tally(c) == target
	if rev {
		target.adds += len(c.out) - active
		c = c.transpose()
		c.lower = 0
		valid = valid && tally(c) == target
	}
	if !valid {
		b.s.Rejected++
		return priceCandidate{}, false
	}
	b.s.ExactDP++
	return priceCandidate{c, target, b.price.total(target), true}, true
}

func (b *pricePlanner) local(g relation, active int) priceCandidate {
	p := b.price
	direct := len(g.edges) - active
	best := priceCandidate{actual: counts{adds: direct}, bound: p.lower(direct, 0)}
	setup := int64(g.rows) + int64(g.cols) + int64(len(g.edges))
	if direct > 0 && charge(&b.left, setup) {
		rows, atoms, rev, w, _ := adjacent(g, math.MaxInt64)
		if charge(&b.left, w) {
			sweepPlan, lam := sweep(rows, atoms)
			if lam {
				b.s.Laminar++
			}
			if rev {
				sweepPlan = sweepPlan.transpose()
				// transpose() assumes that every input was in use.
				// An empty original row was an unused input here.
				sweepPlan.lower += g.rows - active
			}
			best = p.choose(best, b.improve(sweepPlan, lam, direct))
		}
		if !best.ties && b.left > 0 {
			if maxTerms(atoms) < maxTerms(rows) {
				rows, atoms = atoms, rows
				rev = !rev
			}
			// Both searches are exact when they complete. Reserve at
			// least half of the remaining budget for the demand DP.
			allowance := min(maxWindow, b.left/2)
			// With at most four terms a row has at most seven root
			// splits. On tiny budgets avoid setting up two solvers.
			if maxTerms(rows) <= 4 && b.left < 1024 {
				allowance = 0
			}
			local := allowance
			lib, ok := collectWords(rows, atoms, p, &local)
			if ok {
				target, selected, done := lib.selectWords(rows, p, &local, &b.bits)
				if done {
					program := lib.build(rows, len(atoms.offset)-1, selected)
					if z, valid := b.witness(program, target, rev, active); valid {
						b.left -= allowance - local
						b.s.BitDP++
						return z
					}
				}
			}
			b.left -= allowance - local
			allowance = min(maxWindow, b.left)
			local = allowance
			if d, ok := demandSets(rows, len(atoms.offset)-1, &local); ok {
				if target, path, done := d.minimize(p, &local, &b.w); done {
					if z, valid := b.witness(d.build(path), target, rev, active); valid {
						b.left -= allowance - local
						return z
					}
				}
			}
			b.left -= allowance - local
		}
	}
	if best.program.out == nil {
		best.program = individual(g)
	}
	if best.actual.kept == 0 && p.total(best.actual) == best.bound {
		best.ties = true
	}
	return best
}

func (b *pricePlanner) solve(g relation, active int) priceCandidate {
	var parts components
	if charge(&b.left, int64(g.rows)+int64(g.cols)+int64(len(g.edges))) {
		parts = rectangles(g, &b.left, &Stats{})
	}
	if parts.count < 2 {
		return b.local(g, active)
	}
	b.s.Parts += parts.count
	ids := make([]id, g.cols)
	rows := make([]int, g.rows)
	for j := range ids {
		ids[j] = id(j + 1)
	}
	for j := range rows {
		rows[j] = j
	}
	result := priceCandidate{program: start(g.rows, g.cols), ties: true}
	used := joinParts(g, parts, rows, ids, &result.program, func(piece relation) circuit {
		part := b.local(piece, piece.rows)
		result.bound += part.bound
		result.ties = result.ties && part.ties
		return part.program
	})
	result.bound += uint64(used-active) * uint64(b.price.Add)
	result.actual = tally(result.program)
	return result
}

// CompilePriced trades arithmetic against retained sums. Its result
// is never more expensive at the chosen prices than either CompileStream
// with the same Base options or adding each row independently. It certifies
// optimality only when the reported lower bound reaches the cost.
// The budget is in abstract planning steps; see the research note.
func CompilePriced[T Integer](a []T, m, k int, opt PricedOptions) (*Stream, PricedStats, error) {
	p := opt.Prices
	if p.Add == 0 || opt.Budget < 0 {
		return nil, PricedStats{}, ErrPrice
	}
	data, s, g, err := indexAtoms(a, m, k)
	if err != nil {
		return nil, PricedStats{}, err
	}
	out := PricedStats{}
	if s.Nonzeros == 0 {
		out.Base = s
		out.TiesCertified = true
		return &Stream{data: *data}, out, nil
	}
	base := standard(g, &s, opt.Base)
	out.Base = s

	planner := pricePlanner{price: p, left: opt.Budget, s: &out}
	best := priceCandidate{program: base, actual: tally(base), bound: p.lower(s.DirectAdditions, s.LowerBound)}
	none := counts{adds: s.DirectAdditions}
	if p.less(none, best.actual) {
		best.program, best.actual = individual(g), none
	}
	if planner.left > 0 && !(best.actual.kept == 0 && best.bound == p.total(none)) {
		best = p.choose(best, planner.solve(g, s.ActiveRows))
		if !best.ties && planner.left > 0 {
			best = p.choose(best, planner.improve(base, false, s.DirectAdditions))
		}
	}
	result := &Stream{data: *data}
	if err := result.pack(best.program, s.ActiveRows); err != nil {
		return nil, PricedStats{}, err
	}
	out.Additions, out.Shared = best.actual.adds, best.actual.kept
	out.Cost, out.Bound = p.total(best.actual), best.bound
	out.TiesCertified = best.ties || out.Shared == 0 && out.Optimal()
	out.Work = opt.Budget - planner.left
	out.Frontier, out.PeakStates = planner.w.width, planner.w.peak
	out.States, out.Choices = planner.w.states, planner.w.choices
	out.LiveWords, out.WordStates = planner.bits.width, planner.bits.states
	return result, out, nil
}
