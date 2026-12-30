package factorgrid

import "math/bits"

// MergeRoundedStats describes a rounded search over all ordered trees.
// Active and CoreEntries count input positions and terms retained after
// dropping outputs with at most one term. Dense reports the all-nonzero
// search kernel. Checks is the compilation charge, including the input.
//
// Lower and Actual count additions in the direction of Mul. Equality
// certifies optimality in this ordered model. SearchLower and SearchActual
// are the corresponding counts before transposition, i.e. in the direction
// of MulTranspose if ByRows is true. The ratio bound applies to this pair.
type MergeRoundedStats struct {
	Active, CoreEntries       int
	Lower, Actual             int
	SearchLower, SearchActual int
	Dense                     bool
	Checks                    uint64
}

// Number of different rounded values on [0,n]. Each complete band from
// precision*2^i to precision*2^(i+1)-1 contributes precision values.
// Never double precision: it can already occupy the top usable int bit.
func roundedValueCount(n, precision int) uint64 {
	if n <= precision {
		return uint64(n + 1)
	}
	shift := bits.Len(uint(n)) - bits.Len(uint(precision))
	return uint64(shift*precision + (n >> shift) + 1)
}

// Called after roundedFits. Then k <= 2^14 and u,r <= 2^28, so even
// the uncapped products below fit uint64. Count plateau work in either
// direction, capped by the number of cuts over all intervals.
func roundedSearchCharge(k, r, u, P, Q int, dense bool) uint64 {
	d := uint64(k)
	cells, intervals := d*d, d*(d-1)/2
	cuts := intervals * (d + 1) / 3
	h := uint64(bits.Len(uint(k)))
	short := min(cuts, 2*intervals*roundedValueCount(u, Q))
	scan := min(cuts, short*h)
	if dense {
		return 2*cells + scan
	}
	// Charge the full sweep even if the mandatory-pair shortcut wins.
	// Up to 6u signed updates, one exact read per interval and one
	// binary lift per price run use the 2-D tree. The 1-D minimum trees
	// update on runs and search the two short-child ranges.
	runs := min(cuts, intervals*roundedValueCount(r, P))
	return (6*uint64(u)+cells+runs)*h*h + (3*runs+8*intervals)*h + 4*scan
}

// CompileMergeRounded approximates only the choice of an ordered merge
// tree. The program evaluates the original integer matrix exactly modulo
// 2^64. Term and orientation rules are those of CompileMergeSparse.
//
// P and Q must be positive powers of two. They control rounding of local
// excess prices and short-child costs respectively. For k >= 2 active
// inputs, SearchActual is at most SearchLower times
// (1+1/P)*(1+1/Q)^floor(log2 k). The dense kernel omits the P factor.
//
// Checks charges m+n+len(terms) plus the table and search budget in
// docs/MERGE_ROUNDED.md, before allocating quadratic tables. This is a
// work estimate, not a byte limit. Space is O(m+n+len(terms)+k^2).
// On failure the program is nil and the statistics are zero.
func CompileMergeRounded(terms []MergeTerm, m, n, P, Q int, opt MergeSearchOptions) (*MergeTree, MergeRoundedStats, error) {
	var empty MergeRoundedStats
	if P < 1 || P&(P-1) != 0 || Q < 1 || Q&(Q-1) != 0 {
		return nil, empty, ErrShape
	}
	s, err := prepareMergeSearch(terms, m, n, opt)
	if err != nil {
		return nil, empty, err
	}

	k, u := s.k, len(s.core)
	z := MergeRoundedStats{Active: k, CoreEntries: u, Checks: uint64(m + n + len(terms))}
	var depth mergeMax
	if k >= 2 {
		if !roundedFits(k, s.r, u, P, Q) {
			return nil, empty, ErrMergeLimit
		}
		z.Dense = uint64(u) == uint64(k)*uint64(s.r)
		extra := roundedSearchCharge(k, s.r, u, P, Q, z.Dense)
		if extra > s.room {
			return nil, empty, ErrMergeLimit
		}
		z.Checks += extra
		split, lower, actual := roundedIntervals(k, s.r, s.core, P, Q)
		if split == nil {
			return nil, empty, ErrMergeLimit
		}
		z.SearchLower, z.SearchActual = lower, actual
		depth = splitDepth(k, MergeIntervals, split)
	}

	p, err := s.build(depth)
	if err != nil {
		return nil, empty, err
	}
	delta := p.changeInAdds()
	z.Lower, z.Actual = z.SearchLower+delta, z.SearchActual+delta
	return p, z, nil
}
