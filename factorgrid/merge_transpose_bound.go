package factorgrid

import "math/bits"

// MergeTransposeBoundStats describes the fixed tree on Active positions.
// Cover is its worst ratio for additions in the reverse direction, compared
// with all ordered common trees reversed in the same way. Height is the
// corresponding forward bound. With no active positions, Cover is 1 by
// convention and Height is 0.
type MergeTransposeBoundStats struct {
	Active int
	Cover  int
	Height int
}

// CompileMergeTransposeBound chooses a tree from the number of active
// inputs alone. It minimizes the worst reverse addition ratio among such
// fixed trees. Set ByRows to apply that bound to Mul instead of MulTranspose.
// This is not a search for the cheapest tree on the supplied entries.
//
// Terms and limits follow CompileMergeTiers. Checks charges m+n+len(terms)
// since there is no local split search. Time and space are linear in this
// size. See docs/MERGE_TRANSPOSE.md.
func CompileMergeTransposeBound(terms []MergeTerm, m, n int, opt MergeSearchOptions) (*MergeTree, MergeTransposeBoundStats, error) {
	s, err := prepareMergeSearch(terms, m, n, opt)
	if err != nil {
		return nil, MergeTransposeBoundStats{}, err
	}
	depth, z := mergeTransposeShape(s.k)
	p, err := s.build(newMergeMax(depth))
	if err != nil {
		return nil, MergeTransposeBoundStats{}, err
	}
	return p, z, nil
}

// For reverse limit k and proper prefix/suffix limits p,s, the maximum
// leaf count is binomial(p+s,p) up to p+s=k+1. Above that diagonal it
// is the sum of binomial(k+1,i) over k+1-s <= i <= p.
func mergeTransposeShape(d int) ([]int, MergeTransposeBoundStats) {
	z := MergeTransposeBoundStats{Active: d, Cover: 1}
	depth := make([]int, d)
	if d < 2 {
		return depth, z
	}
	k := bits.Len(uint(d+1)) - 1
	z.Cover = k

	// d <= linearMax <= 2^28, so even the entire last row fits int32.
	side := k + 2
	choose := make([]int, side*side)
	choose[0] = 1
	for i := 1; i < side; i++ {
		choose[i*side], choose[i*side+i] = 1, 1
		for j := 1; j < i; j++ {
			choose[i*side+j] = choose[(i-1)*side+j-1] + choose[(i-1)*side+j]
		}
	}
	sum := make([]int, k+1)
	for i := 1; i <= k; i++ {
		sum[i] = sum[i-1] + choose[(k+1)*side+i]
	}
	capacity := func(p, s int) int {
		if p+s <= k+1 {
			return choose[(p+s)*side+p]
		}
		return sum[p] - sum[k-s]
	}

	var visit func(int, int, int, int, int)
	visit = func(lo, n, p, s, h int) {
		if n == 1 {
			z.Height = max(z.Height, h)
			return
		}
		x, y := s-1, p-1
		if p+s > k+1 {
			// Split the index interval into two nearly equal lengths.
			// Its low part belongs to the right subtree.
			y = (k - s + p) / 2
			x = k - y
		}
		// Use any feasible split, preferring nearly equal leaf counts.
		left := max(n-capacity(y, s), min(n/2, capacity(p, x)))
		depth[lo+left] = -h
		visit(lo, left, p, x, h+1)
		visit(lo+left, n-left, y, s, h+1)
	}
	visit(0, d, k, k, 0)
	return depth, z
}
