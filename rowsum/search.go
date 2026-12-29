package rowsum

import "math"

// Combine an independently valid lower bound with the shorter actual
// circuit. No sharing rule below changes the integer arithmetic.
func tighter(a, b circuit) circuit {
	lower := max(a.lower, b.lower)
	if len(b.sums) < len(a.sums) {
		a = b
	}
	a.lower = lower
	return a
}

func (p *planner) improve(a relation, base circuit) circuit {
	if len(base.sums) == base.lower {
		return base
	}
	if p.left.OverlapBudget > 0 {
		rows, atoms, rev, w, ok := adjacent(a, p.left.OverlapBudget)
		if ok {
			p.left.OverlapBudget -= w
			p.stats.OverlapWedges += w
			p.stats.OverlapCores++
			other, lam := sweep(rows, atoms)
			if lam {
				p.stats.LaminarCores++
			}
			if rev {
				other = other.transpose()
			}
			base = tighter(base, other)
			// Sweep compared output rows. The same wedge count also
			// permits maximal pair sharing in the dual orientation.
			if len(base.sums) > base.lower && w < int64(math.MaxInt) {
				alt, _ := greedy(atoms, len(rows.offset)-1)
				if !rev {
					alt = alt.transpose()
				}
				p.stats.PairCores++
				base = tighter(base, alt)
				// If both profiles fit, combine the all-neighbour block
				// counts with the histogram from the dual orientation.
				var extra int64
				for y := 0; y < len(rows.offset)-1; y++ {
					d := int64(len(rows.at(y)))
					extra += d * (d - 1) / 2
				}
				if len(base.sums) > base.lower && extra <= p.left.OverlapBudget {
					p.left.OverlapBudget -= extra
					p.stats.OverlapWedges += extra
					if rev {
						rows, atoms = atoms, rows
					}
					base.lower = max(base.lower, profileLower(rows, atoms))
				}
			}
		}
	}
	if len(base.sums) == base.lower {
		return base
	}
	if p.left.FactorBudget > 0 {
		before := p.left.FactorBudget
		b, done := factor(a, &p.left.FactorBudget)
		p.stats.FactorWork += before - p.left.FactorBudget
		if done {
			p.stats.FactorComplete++
		}
		if b.rows > a.rows {
			p.stats.Factored += b.rows - a.rows
			limit := p.left.FactorBudget
			p.left.FactorBudget = 0
			c := p.solve(b, true)
			p.left.FactorBudget = limit
			base = tighter(base, unfactor(c, a.rows, a.cols))
		}
	}

	if len(base.sums) == base.lower {
		return base
	}
	if p.left.ConflictBudget > 0 {
		for _, rev := range []bool{a.rows < a.cols, a.rows >= a.cols} {
			before := p.left.ConflictBudget
			alt, ok := exactConflict(a, rev, &p.left.ConflictBudget)
			p.stats.ConflictWork += before - p.left.ConflictBudget
			if ok {
				p.stats.ConflictCores++
				return tighter(base, alt)
			}
		}
	}
	if p.left.ExtraBudget > 0 && base.lower < len(base.sums) {
		before := p.left.ExtraBudget
		base = extras(a, base, a.rows < a.cols, &p.left.ExtraBudget)
		p.stats.ExtraWork += before - p.left.ExtraBudget
		if len(base.sums) == base.lower {
			p.stats.ExtraCores++
		}
	}
	return base
}
