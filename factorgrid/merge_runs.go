package factorgrid

// MergeRunStats reports a fixed-price optimization in the direction
// of compilation. Cost = number of references + Price*Runs. This
// score does not price reverse flags, padding or index-width changes.
// Expanded counts binary gates absorbed into outputs. Skipped counts
// zero rows using no reference. Trials counts the feasible arities.
type MergeRunStats struct {
	Price, Runs, Widest, Expanded, Skipped, Trials int
	Cost                                           int64
}

// RunTape keeps the internal program binary. Each contiguous output
// run has a fixed number of terms, chosen by partially inlining
// single-use sums into outputs. No dummy additions or row permutations
// are used. Price is per run in operand words. MaxTerms zero allows
// every feasible arity. Time and space are linear in the tree program
// plus input and output lengths, even with no limit on arity.
func (p *MergeTree) RunTape(maxTerms, price int) (*MergeTape, MergeRunStats, error) {
	var s MergeRunStats
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || maxTerms < 0 || price < 0 || price > linearMax {
		return nil, s, ErrShape
	}
	if maxTerms == 0 {
		maxTerms = linearMax
	}
	a := unpackTape(&p.program)
	runs, s := a.planRuns(maxTerms, price)
	t := a.runStream(runs, &s, 0)
	if int64(len(t.refs))+int64(price)*int64(len(runs)) != s.Cost {
		panic("run price")
	}
	q := p.packTape(&a, t, MergeTapeLayout{Mode: MergeRunTape, Runs: len(runs)})
	q.runs = runs
	return q, s, nil
}

func (a *tapeGraph) planRuns(maxTerms, price int) ([]tapeRun, MergeRunStats) {
	cap := a.capacities(maxTerms)
	runs, v := chooseRuns(cap, price)
	s := MergeRunStats{Price: price, Runs: len(runs), Expanded: v.expanded, Cost: int64(2*len(a.gates)+len(a.roots)) - v.score}
	for _, r := range cap {
		if r == 0 {
			s.Trials += 2
		} else {
			s.Trials += r
		}
	}
	return runs, s
}

// Remove any parent-before-child prefix of the exclusive tree.
// Each expansion into a shared root removes another reference
// from the binary prefix, without changing the output decisions.
func (a *tapeGraph) runStream(runs []tapeRun, s *MergeRunStats, shared int) tapeStream {
	start := a.inputs + len(a.products) + 1
	rolled := 0
	var stack []int
	i := 0
	for _, r := range runs {
		k := int(r.arity)
		s.Widest = max(s.Widest, k)
		for ; i < int(r.end); i++ {
			if k == 0 {
				s.Skipped++
				continue
			}
			if k == 1 {
				if a.roots[i] == 0 {
					rolled++
				}
				continue
			}
			stack = append(stack[:0], a.roots[i])
			for left := k - 1; left > 0; {
				x := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if x < start {
					continue
				}
				v := &a.gates[x-start]
				if v.uses != 1 {
					continue
				}
				v.keep = false
				stack = append(stack, v.y, v.x)
				left--
			}
		}
	}
	t := a.encode(false, 0)
	t.lengths = nil
	if rolled > 0 {
		// Empty outputs in a one-term run read the immutable zero at
		// address zero. Empty outputs in a zero-term run cost no address.
		x := make([]uint32, len(t.refs)+rolled)
		j := 2*(len(a.gates)-s.Expanded) - shared
		copy(x, t.refs[:j])
		at := j
		i = 0
		for _, r := range runs {
			k := int(r.arity)
			for ; i < int(r.end); i++ {
				if a.roots[i] != 0 {
					copy(x[at:at+k], t.refs[j:j+k])
					j += k
				}
				at += k
			}
		}
		t.refs = x
	}
	return t
}
