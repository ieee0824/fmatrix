package factorgrid

import "math/bits"

// ceil(sqrt(base*span/2^level)) = floor(sqrt((product-1)>>level))+1.
func growthWidth(base, span, level int) int {
	z := (uint64(base)*uint64(span) - 1) >> level
	var a uint64
	for bit := uint64(1) << (bits.Len64(z) / 2); bit != 0; bit >>= 1 {
		y := a | bit
		if y*y <= z {
			a = y
		}
	}
	return int(a + 1)
}

func planGrowth(d, base int, room uint64) (tierLayout, error) {
	if base < 3 {
		return tierLayout{}, ErrShape
	}
	return planLevels(d, base, room, func(span, level int) int { return growthWidth(base, span, level) })
}

// CompileMergeGrowth groups consecutive active leaves in stages. The
// first degree is base (>=3), then ceil(sqrt(base*span/2^level)) at
// each zero-based level, allowing a short final group. Local searches
// and Checks accounting are identical to CompileMergeTiers.
//
// At fixed base, planning time and space are linear in the sparse
// input size. The worst addition ratio in the construction direction
// compared to ordered trees is at most 2*log_{3/2}(ln d)+O(1) on d
// active leaves. Arithmetic is exact.
func CompileMergeGrowth(terms []MergeTerm, m, n, base int, opt MergeSearchOptions) (*MergeTree, MergeTierStats, error) {
	var z MergeTierStats
	if base < 3 {
		return nil, z, ErrShape
	}
	s, e := prepareMergeSearch(terms, m, n, opt)
	if e != nil {
		return nil, z, e
	}
	t, e := planGrowth(s.k, base, s.room)
	if e != nil {
		return nil, z, e
	}
	return s.compileLevels(t)
}
