package main

import (
	"fmt"
	"math/big"
	"math/bits"
)

// Only tiny obstructions and the maximum deficiency have few enough
// witnesses to enumerate their column sets individually.
type rareCases struct {
	short []set
	worst map[set]bool
}

func (s set) size() int {
	return bits.OnesCount64(s.lo) + bits.OnesCount64(s.hi)
}

func (s set) union(t set) set {
	return set{s.lo | t.lo, s.hi | t.hi}
}

func (s *set) pop() int {
	if s.lo != 0 {
		i := bits.TrailingZeros64(s.lo)
		s.lo &= s.lo - 1
		return i
	}
	i := bits.TrailingZeros64(s.hi)
	s.hi &= s.hi - 1
	return 64 + i
}

func (s set) with(i int) set {
	if i < 64 {
		s.lo |= 1 << i
	} else {
		s.hi |= 1 << (i - 64)
	}
	return s
}

func subsets(pool, picked set, need int, visit func(set)) {
	if need == 0 {
		visit(picked)
		return
	}
	for pool.size() >= need {
		i := pool.pop()
		subsets(pool, picked.with(i), need-1, visit)
	}
}

func (r *rareCases) collect(b, n int, trapped set) {
	if b == 8 || b == 9 {
		subsets(trapped, set{}, b+1, func(p set) {
			// Require the exact neighborhood and at least two incidences
			// per slot so that a column set is retained at most once.
			var once, twice uint32
			for s := p; s.size() != 0; {
				mask := choices(s.pop())
				twice |= once & mask
				once |= mask
			}
			if bits.OnesCount32(once) == b && twice == once {
				r.short = append(r.short, p)
			}
		})
	}
	if (b == 10 || b == 11) && n >= b+5 {
		subsets(trapped, set{}, b+5, func(p set) {
			subsets(set{^p.lo, ^p.hi}, p, degree-b-5, func(row set) {
				r.worst[row] = true
			})
		})
	}
}

func (r *rareCases) report() {
	// Truncate inclusion-exclusion after the pair terms for a lower
	// bound on the union of all retained small obstructions.
	var first, pair [columns + 1]uint64
	for i, s := range r.short {
		first[s.size()]++
		for _, t := range r.short[:i] {
			pair[s.union(t).size()]++
		}
	}
	lower := new(big.Int)
	for size := 0; size <= degree; size++ {
		n := int64(first[size]) - int64(pair[size])
		lower.Add(lower, mul(big.NewInt(n), choose(columns-size, degree-size)))
	}
	fmt.Printf("short9=%d short10=%d lower=%s (%s) exact_gap5=%d (%s)\n",
		first[9], first[10], lower, probability(lower), len(r.worst), probability(big.NewInt(int64(len(r.worst)))))
}
