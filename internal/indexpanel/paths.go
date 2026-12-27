//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe && tagsprobe && votesprobe && gridprobe && duoprobe && pathsprobe)

package indexpanel

import "math/bits"

// PathPlan executes a uniform two-table product, then applies the
// minimum number of signed column updates for the supplied label pair.
type PathPlan struct {
	base *DuoPlan
	fix  []uint32
}

func (p *PathPlan) Bytes() int       { return p.base.Bytes() + 4*len(p.fix) }
func (p *PathPlan) WorkLen4() int    { return p.base.WorkLen4() }
func (p *PathPlan) Corrections() int { return max(0, len(p.fix)-1) }

func (p *PathPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.base == nil {
		return ErrShape
	}
	if err := p.base.Mul4(dst, b, w); err != nil {
		return err
	}
	applyVoteFix(dst, b, p.fix)
	return nil
}

// A zero covered twice needs two negative events at the same address.
func (g *repairGraph) corrections(n int) ([]uint32, bool) {
	if n == 0 {
		return nil, true
	}
	fix := make([]uint32, n+1)
	next, last := 1, len(fix)
	for e, x := range g.rows {
		p := g.sides[0].terms[g.sides[0].code[e]]
		d := g.sides[1].terms[g.sides[1].code[e]]
		for h, w := range x {
			key := uint32(e)<<8 | uint32(h)<<5
			a, b := p[h], d[h]
			add := w &^ (a | b)
			for add != 0 {
				if next >= last {
					return nil, false
				}
				fix[next] = key | uint32(bits.TrailingZeros32(add))
				next++
				add &= add - 1
			}
			for _, sub := range [2]uint32{(a &^ w) | (w & a & b), b &^ w} {
				for sub != 0 {
					if next >= last {
						return nil, false
					}
					last--
					fix[last] = key | uint32(bits.TrailingZeros32(sub))
					sub &= sub - 1
				}
			}
		}
	}
	fix[0] = uint32(next - 1)
	return fix, next == last
}

// PackPaths takes one byte from each table per row. Each alphabet must
// be numbered consecutively from 0. The limit bounds unit updates, not
// exceptional rows. A nil plan without error is a certified rejection:
// the second return value is a lower bound greater than limit. Otherwise
// the count is the achieved optimum. No input slice is retained.
func PackPaths(a []int8, m, k int, left, right []byte, limit int, mode DuoMode) (*PathPlan, int, error) {
	if limit < 0 || mode > DuoEarly {
		return nil, 0, ErrShape
	}
	rows, active, err := peelRows(a, m, k)
	if err != nil {
		return nil, 0, err
	}
	return repairLabeled(rows, active, k, left, right, limit, mode)
}

func repairLabeled(rows []peelMask, active peelMask, k int, left, right []byte, limit int, mode DuoMode) (*PathPlan, int, error) {
	var g repairGraph
	if !g.build(rows, active, left, right) {
		return nil, 0, ErrShape
	}
	count, ok := g.solve(limit)
	if !ok {
		return nil, count, nil
	}
	fix, ok := g.corrections(count)
	if !ok {
		return nil, 0, ErrShape
	}
	p, err := emitPeel(g.sides[:], len(rows), k)
	if err != nil {
		return nil, 0, err
	}
	q, err := PackDuo(p, mode)
	if err != nil {
		return nil, 0, err
	}
	return &PathPlan{q, fix}, count, nil
}

// Use the first byte and the projection on immovable residual columns.
// The solver fixes the labels, but may approximate any column at unit cost.
func repairTags(rows []peelMask) ([]byte, []byte, bool) {
	first, _ := anchorFirst(rows)
	var movable peelMask
	for _, v := range first.terms {
		movable = anchorOr(movable, tagFree(v))
	}
	right := make([]byte, len(rows))
	var tags anchorDict
	for i, r := range rows {
		u := tags.lookup(tagRemove(r, movable), true)
		if u < 0 {
			return nil, nil, false
		}
		right[i] = byte(u)
		rows[i] = anchorOr(r, first.terms[first.code[i]])
	}
	return first.code, right, true
}

// PackPathTags reports -1 (no plan and no error) for more than 256
// immutable labels. No claim on the minimum for other labelings follows.
func PackPathTags(a []int8, m, k, limit int, mode DuoMode) (*PathPlan, int, error) {
	if limit < 0 || mode > DuoEarly {
		return nil, 0, ErrShape
	}
	rows, active, err := peelRows(a, m, k)
	if err != nil {
		return nil, 0, err
	}
	l, r, ok := repairTags(rows)
	if !ok {
		return nil, -1, nil
	}
	return repairLabeled(rows, active, k, l, r, limit, mode)
}
