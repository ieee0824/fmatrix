package factorgrid

import "errors"

// ErrMergeTieWidth means a row (column with ByRows) has more than
// three nonzeros. The exact tie-breaking search does not fall back to
// an unrestricted primary-only optimizer.
var ErrMergeTieWidth = errors.New("factorgrid: merge tie search supports at most three nonzeros per output")

// MergeTieStats describes the chosen tree and the predicted layout of
// tree.Tape(Mode). Additions is the tree's minimum count for Mul, before
// inlining. Extra is the increase in either direction after inlining.
// The remaining counts use the orientation in which the tree was built.
// Pairs counts distinct consecutive pairs, whether selected or not.
// Triples counts distinct three-term rows, ignoring multiplicity.
// Nonempty counts physical nonempty outputs, including singletons.
// Named, References and Headers agree with the corresponding tape fields.
type MergeTieStats struct {
	Mode                       MergeTapeMode
	Active, Nonempty           int
	Pairs, Triples             int
	Additions, FoldNamed       int
	Named, References, Headers int
	Extra                      int
	Splits                     uint64
}

// CompileMergeTie first minimizes additions over ordered common trees.
// Among these it minimizes References+Headers for MergeFoldTape or
// MergeTrimTape. A Trim tie prefers fewer extra additions. The returned
// tree is not inlined; call tree.Tape(mode) to obtain that representation.
// No guarantee is made for bytes, working memory or execution time.
//
// An output with more than three terms gives ErrMergeTieWidth. Use
// ByRows to apply the limit to columns and build the transposed program.
// Terms have the same contract as CompileMergeSparse. Unsupported modes
// (including the fixed-arity MergeBinaryTape) give ErrShape.
//
// With s terms and k positions in outputs of length >= 2, Checks charges
// m+n+s, then k*k+(k*k*k-k)/6. The initial charge precedes term checks.
// The square must fit the usual linearMax array bound. Gates applies to
// expressions in the unexpanded tree, including coefficient products.
// Limit failures give ErrMergeLimit. Time O(m+n+s+k^3), space O(m+n+s+k^2).
func CompileMergeTie(terms []MergeTerm, m, n int, mode MergeTapeMode, opt MergeSearchOptions) (*MergeTree, MergeTieStats, error) {
	var empty MergeTieStats
	if mode != MergeFoldTape && mode != MergeTrimTape {
		return nil, empty, ErrShape
	}
	s, err := prepareMergeSearch(terms, m, n, opt)
	if err != nil {
		return nil, empty, err
	}
	z := MergeTieStats{Mode: mode, Active: s.k}
	for i := 0; i < len(s.order); {
		start := i
		out := s.entries[s.order[i]].out
		for i < len(s.order) && s.entries[s.order[i]].out == out {
			i++
		}
		if i-start > 3 {
			return nil, empty, ErrMergeTieWidth
		}
		z.Nonempty++
	}

	var depth mergeMax
	var total tieScore
	if s.k >= 2 {
		k := uint64(s.k)
		if k*k > uint64(linearMax) {
			return nil, empty, ErrMergeLimit
		}
		// Only form the cube after bounding k*k.
		z.Splits = (k*k*k - k) / 6
		if z.Splits+k*k > s.room {
			return nil, empty, ErrMergeLimit
		}
		index := s.tiePairs(len(terms) - z.Nonempty)
		z.Pairs, z.Triples = len(index.pairs), index.base.adds
		split, price := index.solve(mode == MergeTrimTape)
		total = price
		depth = splitDepth(s.k, MergeIntervals, split)
	}
	p, err := s.build(depth)
	if err != nil {
		return nil, empty, err
	}
	z.Additions = total.adds + p.changeInAdds()
	z.FoldNamed = total.named
	if mode == MergeTrimTape {
		z.Extra = total.extra
	}
	z.Named = total.named - z.Extra
	z.References = total.adds + total.named + z.Nonempty
	z.Headers = z.Named + s.r
	return p, z, nil
}

// The constant contribution from distinct three-term outputs is added
// only once, at the root. Each split contributes the following three
// counts for pairs of atoms separated for the first time by that split.
// The third count can be negative before the final correction.
type tieScore struct{ adds, named, extra int }

func (v tieScore) plus(w tieScore) tieScore {
	return tieScore{v.adds + w.adds, v.named + w.named, v.extra + w.extra}
}

func (v tieScore) minus(w tieScore) tieScore {
	return tieScore{v.adds - w.adds, v.named - w.named, v.extra - w.extra}
}

func (v tieScore) better(w tieScore, trim bool) bool {
	if v.adds != w.adds {
		return v.adds < w.adds
	}
	if trim {
		x, y := 2*v.named-v.extra, 2*w.named-w.extra
		if x != y {
			return x < y
		}
		return v.extra < w.extra
	}
	return v.named < w.named
}

// Sweep inclusive right endpoints. A rectangle [lo,hi] x (a,b] is
// accumulated in descending order of the left endpoint and ascending
// order of the split. Its corners always have split > left, so the
// unused half of the table need not be visited.
func (p tieIndex) solve(trim bool) ([]int, tieScore) {
	d := len(p.head)
	delta := make([]tieScore, d*d)
	dp := make([]tieScore, d*d)
	split := make([]int, d*d)
	col := make([]tieScore, d)
	for h := 1; h < d; h++ {
		p.advance(h, delta)
		clear(col[:h+1])
		for l := h - 1; l >= 0; l-- {
			var local, best tieScore
			cut := 0
			for k := l + 1; k <= h; k++ {
				col[k] = col[k].plus(delta[l*d+k])
				local = local.plus(col[k])
				price := dp[l*d+k-1].plus(dp[k*d+h]).plus(local)
				if cut == 0 || price.better(best, trim) {
					best, cut = price, k
				}
			}
			dp[l*d+h], split[l*d+h] = best, cut
		}
	}
	return split, dp[d-1].plus(p.base)
}
