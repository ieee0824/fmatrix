package factorgrid

import "slices"

// MergeJoin chooses the connector above a sequence of consecutive
// subtrees. All modes preserve the order of the leaves. The two flat
// modes can cost more split trials than the supplied hierarchy.
type MergeJoin uint8

const (
	MergeJoinMinimax  MergeJoin = iota // binary, minimize maximum weighted depth
	MergeJoinBalanced                  // binary, halve the number of pieces
	MergeJoinLeft                      // binary, extend the first piece rightwards
	MergeJoinFlat                      // allow every binary refinement at the top
	MergeJoinEnds                      // fix both end pairs first if at least four pieces
)

// MergeJoinStats compares the two sharp reverse ratios, total split
// counts and the forward height lower bounds in MERGE_FORWARD_BUDGET.
// Pieces is 1 if no eligible separation was found and 0 for no leaves.
type MergeJoinStats struct {
	Pieces, BeforeCover, Cover  int
	BeforeHeight, Height, Width int
	BeforeSplits, Splits        uint64
}

type joinPiece struct {
	lo, hi, weight, suffix, prefix int
}

type joinInfo struct {
	cover, height, degree int
	splits                uint64
}

// Height is one at a group of physical leaves. To the height of any
// nonleaf child add one at either end, two at an interior position.
// h is already validated. If cut, collapse every subtree satisfying
// S+P<=w+1 into one candidate piece.
func (h MergeHierarchy) joinInfo(w int, cut bool) (joinInfo, []joinPiece, error) {
	var z joinInfo
	var shape []coverShape
	var weight, start []int
	var list []joinPiece
	for j, m := range h {
		if m == 0 {
			shape = append(shape, coverShape{any: 1})
			weight = append(weight, 0)
			if cut {
				start = append(start, len(list))
				list = append(list, joinPiece{lo: j, hi: j + 1})
			}
			continue
		}
		if uint64(m)*uint64(m) > uint64(linearMax) {
			return z, nil, ErrMergeLimit
		}
		z.degree = max(z.degree, m)
		z.splits += levelCost(m, m)
		i := len(shape) - m
		v := degreeCoverGroup(shape[i:])
		ht := 1
		for k, p := range weight[i:] {
			if p != 0 {
				q := p + 1
				if k > 0 && k+1 < m {
					q++
				}
				ht = max(ht, q)
			}
		}
		shape = append(shape[:i], v)
		weight = append(weight[:i], ht)
		if cut {
			first := start[i]
			start = start[:i+1]
			if v.suffix+v.prefix <= w+1 {
				a := joinPiece{list[first].lo, j + 1, ht, v.suffix, v.prefix}
				list = append(list[:first], a)
			}
		}
	}
	z.cover = 1
	if len(shape) > 0 {
		z.cover = shape[0].any
		z.height = weight[0]
	}
	return z, list, nil
}

// Each piece i needs a distinct increasing position j in [1,w]
// satisfying suffix_i <= j <= w+1-prefix_i. Earliest placement is
// feasible iff any placement is. After that ANY ordered connector
// has reverse cover <= w. See docs/MERGE_JOINS.md.
func joinFits(p []joinPiece, w int) bool {
	last := 0
	for _, s := range p {
		last = max(last+1, s.suffix)
		if last > w || last+s.prefix > w+1 {
			return false
		}
	}
	return true
}

// Pack ordered dyadic intervals of lengths 2^weight from the left.
// The descending stack records the nonzero bits of the end coordinate.
// Empty padding adds no vertices. A carry with two occupied subtrees
// emits one binary join. The final fold suppresses all unary vertices.
func minimaxJoin(h MergeHierarchy, p []joinPiece) MergeHierarchy {
	out := make(MergeHierarchy, 0, len(h))
	var stack []int
	push := func(a int) {
		for len(stack) != 0 && stack[len(stack)-1] == a {
			stack = stack[:len(stack)-1]
			out = append(out, 2)
			a++
		}
		stack = append(stack, a)
	}
	for _, x := range p {
		a := x.weight
		if len(stack) > 0 && stack[len(stack)-1] < a {
			stack = stack[:len(stack)-1]
			for len(stack) > 0 && stack[len(stack)-1] < a {
				out = append(out, 2)
				stack = stack[:len(stack)-1]
			}
			push(a)
		}
		out = append(out, h[x.lo:x.hi]...)
		push(a)
	}
	for i := 1; i < len(stack); i++ {
		out = append(out, 2)
	}
	return out
}

func buildJoin(h MergeHierarchy, p []joinPiece, mode MergeJoin) MergeHierarchy {
	if mode == MergeJoinMinimax {
		return minimaxJoin(h, p)
	}
	out := make(MergeHierarchy, 0, len(h))
	if mode == MergeJoinBalanced {
		var emit func(int, int)
		emit = func(l, r int) {
			if r-l == 1 {
				x := p[l]
				out = append(out, h[x.lo:x.hi]...)
				return
			}
			k := (l + r) / 2
			emit(l, k)
			emit(k, r)
			out = append(out, 2)
		}
		emit(0, len(p))
		return out
	}
	for i, x := range p {
		out = append(out, h[x.lo:x.hi]...)
		if mode == MergeJoinLeft && i > 0 ||
			mode == MergeJoinEnds && len(p) >= 4 && (i == 1 || i == len(p)-1) {
			out = append(out, 2)
		}
	}
	if mode == MergeJoinFlat || mode == MergeJoinEnds {
		q := len(p)
		if mode == MergeJoinEnds && q >= 4 {
			q -= 2
		}
		out = append(out, q)
	}
	return out
}

// RejoinMergeHierarchy finds consecutive subtrees whose top can be
// rewired without increasing the worst transpose ratio. The returned
// hierarchy owns its storage. Binary modes never increase the split
// count. Other modes report their full charge; compare Splits and
// Width to the caller's budget before compiling. No bound on a
// particular matrix's change in additions is implied. Linear work
// and space, including on very deep trees.
func RejoinMergeHierarchy(active int, h MergeHierarchy, mode MergeJoin) (MergeHierarchy, MergeJoinStats, error) {
	var z MergeJoinStats
	if mode > MergeJoinEnds {
		return nil, z, ErrShape
	}
	w, err := MergeHierarchyTransposeRatio(active, h)
	if err != nil {
		return nil, z, err
	}
	old, p, err := h.joinInfo(w, true)
	if err != nil {
		return nil, z, err
	}
	z.BeforeCover, z.BeforeHeight, z.BeforeSplits = w, old.height, old.splits
	z.Pieces = len(p)
	var out MergeHierarchy
	if len(p) < 2 || !joinFits(p, w) {
		z.Pieces = min(1, len(p))
		out = slices.Clone(h)
	} else {
		out = buildJoin(h, p, mode)
	}
	a, _, err := out.joinInfo(w, false)
	if err != nil {
		return nil, MergeJoinStats{}, err
	}
	z.Width, z.Cover, z.Height, z.Splits = a.degree, a.cover, a.height, a.splits
	if a.cover > w || mode <= MergeJoinLeft && a.splits > old.splits {
		panic("invalid ordered join")
	}
	return out, z, nil
}
