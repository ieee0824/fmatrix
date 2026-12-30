package factorgrid

import "errors"

// ErrMergeExcess certifies an insufficient numerical allowance over
// Mandatory. ErrMergeLimit describes a resource limit and by itself
// implies no numerical impossibility.
var ErrMergeExcess = errors.New("factorgrid: no ordered merge tree within the addition allowance")

// Mandatory counts distinct consecutive nonzero pairs. Lower includes
// a maximum weight packing of failed intervals. Both are adjusted for
// the direction of Mul. On success Lower is exact. Paid is the number
// of branches with positive excess, not the total extra additions.
type MergeExcessStats struct {
	Active, Mandatory, Lower int
	Budget, Updates, Paid    int
}

// Failed intervals can share a leaf if their internal boundaries are
// disjoint. dp[l] is final before committing any failures from l.
func (a excessFront) packed() int {
	if a.d < 2 {
		return 0
	}
	dp := make([]int, a.d)
	for l := 0; l < a.d; l++ {
		if l != 0 {
			dp[l] = max(dp[l], dp[l-1])
		}
		for b, t := range a.row(l) {
			if t == a.d {
				break
			}
			dp[t] = max(dp[t], dp[l]+b+1)
		}
	}
	return dp[a.d-1]
}

func (s *mergeSearch) excessCorrection() int {
	if !s.opt.ByRows {
		return 0
	}
	delta := 0
	used := make([]bool, s.d)
	prev := -1
	for _, id := range s.order {
		v := s.entries[id]
		if v.out != prev {
			delta++
			prev = v.out
		}
		if !used[v.leaf] {
			delta--
			used[v.leaf] = true
		}
	}
	return delta
}

// CompileMergeExcess returns an optimal ordered merge tree if its
// additions are within extra of the mandatory pair count. On numerical
// failure it returns nil, a certified lower bound and ErrMergeExcess.
//
// With k active leaves, s nonzeros and K=1+extra capped at one plus
// the number of repeated pair occurrences, Checks charges m+n+s and
// K*(core entries + k*K) if k>=2. Time O((m+n+s*K+k*K*K) log(m+n+s+2)),
// space O(m+n+s+k*K).
func CompileMergeExcess(terms []MergeTerm, m, n, extra int, opt MergeSearchOptions) (*MergeTree, MergeExcessStats, error) {
	var z MergeExcessStats
	if extra < 0 {
		return nil, z, ErrShape
	}
	s, err := prepareMergeSearch(terms, m, n, opt)
	if err != nil {
		return nil, z, err
	}
	delta := s.excessCorrection()
	d := s.k
	if d < 2 {
		p, e := s.build(mergeMax{})
		if e != nil {
			return nil, z, e
		}
		z.Mandatory, z.Lower = delta, delta
		return p, z, nil
	}
	pairs := scanExcessPairs(d, s.r, s.core)
	base := len(pairs.groups)
	K := 1 + min(extra, len(pairs.leftH)-base)
	size := uint64(d) * uint64(K)
	if size > uint64(linearMax)/2 || uint64(len(s.core))+size > s.room/uint64(K) {
		return nil, z, ErrMergeLimit
	}
	f := excessFrontiers(pairs, K)
	z = MergeExcessStats{Active: d, Mandatory: base + delta, Lower: base + delta + f.packed(), Budget: K - 1, Updates: f.updates}
	if f.budget(0, d) == K {
		return nil, z, ErrMergeExcess
	}
	_, g := mergeGuards(d, s.r, s.core)
	priority, paid := f.reconstruct(g)
	z.Paid = paid
	p, err := s.build(newMergeMax(priority))
	if err != nil {
		return nil, MergeExcessStats{}, err
	}
	return p, z, nil
}
