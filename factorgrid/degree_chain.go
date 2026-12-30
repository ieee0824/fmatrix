package factorgrid

import "slices"

// Restrict every pass to consecutive items in the sorted support.
// Internal edges have zero loss. At a fixed end all candidates
// therefore pay the same exit loss, and extending the beginning
// changes capacity by a prefix sum. Keep the cheapest viable
// predecessor in a sliding minimum queue.
func (t *degreePrices) chain(limit int, room uint64) ([]uint64, uint64) {
	n := len(t.levels)
	prefix := make([]int, n)
	for i := 1; i < n; i++ {
		prefix[i] = prefix[i-1] + t.step[i-1][i].words
	}
	type link struct {
		start int
		cost  uint64
	}
	prev := make([]int, n)
	q := make([]link, 0, n)
	cost := uint64(0)
	for i := range n {
		if cost <= room {
			for len(q) > 0 && q[len(q)-1].cost > cost {
				q = q[:len(q)-1]
			}
			q = append(q, link{i, cost})
		}
		end := t.step[i][n]
		for len(q) > 0 && prefix[i]-prefix[q[0].start]+end.words > limit {
			q = q[1:]
		}
		if len(q) == 0 {
			return nil, room + 1
		}
		cost = room + 1
		if end.lost <= room-q[0].cost {
			prev[i] = q[0].start
			cost = q[0].cost + end.lost
			if i < n-1 {
				cost += t.copies
			}
		}
	}
	if cost > room {
		return nil, cost
	}
	var groups []uint64
	for j := n; j > 0; {
		i := prev[j-1]
		var g uint64
		for _, u := range t.levels[i:j] {
			g |= uint64(1) << u
		}
		groups = append(groups, g)
		j = i
	}
	slices.Reverse(groups)
	return groups, cost
}

// Consecutive returns a minimum-addition plan under a word limit
// when a pass must take consecutive entries of the nonzero support.
// Absent degrees between those entries still cost no output slots.
// The limit covers WorkLen, including control. It excludes storage
// for the plan and an input copy needed for in-place multi-pass use.
func (p *DegreePlan) Consecutive(limit int) (*DegreePlan, error) {
	base, err := p.unsplit(limit)
	if err != nil || base.work <= limit {
		return base, err
	}
	v, e := base.prices()
	if e != nil {
		return nil, e
	}
	if !v.singletonFits(limit) {
		return nil, ErrWork
	}
	groups, cost := v.chain(limit, base.splitRoom())
	if groups == nil || cost > base.splitRoom() {
		return nil, ErrShape
	}
	return base.partition(groups)
}

func (p *DegreePlan) unsplit(limit int) (*DegreePlan, error) {
	if p == nil || p.m == 0 || limit < 0 {
		return nil, ErrShape
	}
	if len(p.passes) < 2 {
		return p, nil
	}
	var mask uint64
	for _, g := range p.passes {
		mask |= g.mask
	}
	return p.partition([]uint64{mask})
}
