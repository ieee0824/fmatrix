package factorgrid

import "math/bits"

// WithWorkLimit minimizes additions over all disjoint partitions of
// this support that satisfy limit in int64 words. It uses the same
// per-pass storage rule and physical copy handling as CompileDegrees.
// Search can be exponential in the number of nonzero degrees. For
// ordered passes only, use Consecutive. Extra storage to alias a
// multi-pass input and output is excluded from the limit.
func (p *DegreePlan) WithWorkLimit(limit int) (*DegreePlan, error) {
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
	chosen, _ := v.best(limit, base.splitRoom())
	if chosen == nil {
		return nil, ErrShape
	}
	return base.partition(chosen)
}

type degreeSearch struct {
	*degreePrices
	limit         int
	words, prefix []int
	member, bound []uint64
	answer        []uint64
	bestLoss      uint64
}

// A partial partition assigns the largest levels first. Each pass
// is identified by the index of the smallest level it contains.
// The terminal bit n represents the option of opening a new pass.
func (t *degreePrices) best(limit int, room uint64) ([]uint64, uint64) {
	n := len(t.levels)
	groups, loss := t.chain(limit, room)
	if loss == 0 {
		return groups, loss
	}
	s := degreeSearch{degreePrices: t, limit: limit,
		words: make([]int, n+1), prefix: make([]int, n+1),
		member: make([]uint64, n+1), bound: make([]uint64, n+1),
		bestLoss: min(loss, room+1), answer: groups}
	for i := 0; i < n; i++ {
		if i > 0 {
			s.prefix[i] = s.prefix[i-1] + t.step[i-1][i].words
		}
		// The next level of i must fit with i even when everything
		// else is removed. The first feasible pair gives a lower bound
		// on its loss, ignoring competition for the same next level.
		j := i + 1
		for j < n && t.step[i][j].words+t.step[j][n].words > limit {
			j++
		}
		v := t.step[i][j].lost
		s.bound[i+1] = s.bestLoss
		if v < s.bestLoss && s.bound[i] < s.bestLoss-v {
			s.bound[i+1] = s.bound[i] + v
		}
	}
	if s.bound[n] < s.bestLoss {
		s.search(n-1, 0, 0)
	}
	return s.answer, s.bestLoss
}

func (s *degreeSearch) search(i int, active, loss uint64) {
	n := len(s.levels)
	for candidates := active | uint64(1)<<n; candidates != 0; candidates &= candidates - 1 {
		j := bits.TrailingZeros64(candidates)
		step := s.step[i][j]
		// Examine first levels in increasing order. Every subsequent
		// choice loses at least as many shared additions.
		if loss >= s.bestLoss || step.lost >= s.bestLoss-loss {
			return
		}
		next := loss + step.lost
		if j == n && active != 0 {
			next += s.copies
		}
		if next >= s.bestLoss || s.bound[i] >= s.bestLoss-next {
			return
		}
		at := s.words[j] + step.words
		if at > s.limit {
			continue
		}
		// Only touch the unused entry i. Higher entries are unchanged
		// so backtracking needs no copies of the other passes.
		s.words[i] = at
		s.member[i] = s.member[j] | uint64(1)<<s.levels[i]
		other := active &^ (uint64(1) << j)
		if at+s.prefix[i] <= s.limit {
			// The entire lower prefix fits. Internal losses are zero.
			// The current bound is attained even without considering
			// the remaining higher-cost choices at this node.
			g := s.member[i]
			for _, d := range s.levels[:i] {
				g |= uint64(1) << d
			}
			s.answer = append(s.answer[:0], g)
			for x := other; x != 0; x &= x - 1 {
				s.answer = append(s.answer, s.member[bits.TrailingZeros64(x)])
			}
			s.bestLoss = next
			return
		}
		s.search(i-1, other|uint64(1)<<i, next)
	}
}
