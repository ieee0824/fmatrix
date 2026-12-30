package factorgrid

import (
	"math/bits"
	"slices"
)

// MergeSafeJoinStats compares structural costs of the input and result.
// ForwardBound is an inclusive upper bound on the returned hierarchy's
// worst forward addition ratio. It is zero for fewer than two inputs.
// Height is the weighted internal height P, not generally the exact ratio.
// Pieces counts the selected plan's parts, or one if no plan was used.
type MergeSafeJoinStats struct {
	Pieces, BeforeCover, Cover int
	BeforeHeight, Height       int
	BeforeWidth, Width         int
	BeforeSplits, Splits       uint64
	ForwardBound               int
	Changed                    bool
}

// PlanSafeMergeJoin preserves leaf order and never increases the worst
// forward or transpose addition ratio, the peak degree or the split count.
// If the input's transpose ratio is w, the output's worst forward ratio
// is at most w + ceil(log2 w). This concerns suprema over matrices, not
// the addition count for any particular matrix. The result owns its slice.
// Construction and proofs are in docs/MERGE_SAFEJOIN.md.
func PlanSafeMergeJoin(active int, h MergeHierarchy) (MergeHierarchy, MergeSafeJoinStats, error) {
	var z MergeSafeJoinStats
	w, err := MergeHierarchyTransposeRatio(active, h)
	if err != nil {
		return nil, z, err
	}
	z.BeforeCover, z.Cover = w, w
	z.Pieces = min(active, 1)
	if active < 2 {
		return slices.Clone(h), z, nil
	}
	x, err := indexSafeJoin(h, &z)
	if err != nil {
		return nil, MergeSafeJoinStats{}, err
	}
	root := x[len(x)-1]
	z.BeforeHeight, z.Height = int(root.p), int(root.p)
	z.Splits, z.Width = z.BeforeSplits, z.BeforeWidth
	limit := w + bits.Len(uint(w-1))
	z.ForwardBound = min(limit, z.Height+2)
	if int(root.a+root.b) <= w+1 {
		return slices.Clone(h), z, nil
	}
	parts, onlyBinary := x.diagonal(h, int32(w+1))
	if len(parts) < 2 {
		panic("safe join: incomplete diagonal")
	}
	steps, height, ceil := x.connector(h, parts)
	if ceil > limit {
		panic("safe join: invalid forward ceiling")
	}
	// When all opened nodes are binary, the input connector was itself
	// among the competitors. Otherwise choose against an integer bound.
	// If the candidate is rejected here, the original also meets ceil.
	z.ForwardBound = min(z.ForwardBound, ceil)
	if !onlyBinary && ceil > z.BeforeHeight &&
		(ceil != z.BeforeHeight+1 || !x.aboveNext(h)) {
		return slices.Clone(h), z, nil
	}
	out := make(MergeHierarchy, 0, 2*active-1)
	for i, a := range parts {
		out = append(out, h[a.lo:a.hi]...)
		if a.wrap > 0 {
			out = append(out, int(a.wrap))
		}
		for j := 0; j < steps[i]; j++ {
			out = append(out, 2)
		}
	}
	z.Pieces, z.Height = len(parts), height
	z.Cover, err = MergeHierarchyTransposeRatio(active, out)
	z.Splits, z.Width = 0, 0
	for _, m := range out {
		if m > 0 {
			z.Splits += levelCost(m, m)
			z.Width = max(z.Width, m)
		}
	}
	if err != nil || z.Cover > w || z.Splits > z.BeforeSplits || z.Width > z.BeforeWidth || z.Height > z.ForwardBound {
		panic("safe join: invalid result")
	}
	z.Changed = !slices.Equal(h, out)
	return out, z, nil
}

// The maximum postfix index is below 2*linearMax. Keep the links in
// 32 bits and walk even a long comb without recursing on the hierarchy.
type safeJoinNode struct {
	lo, first, next int32
	a, b, p         int32
}
type safeJoinIndex []safeJoinNode

func indexSafeJoin(h MergeHierarchy, z *MergeSafeJoinStats) (safeJoinIndex, error) {
	x := make(safeJoinIndex, len(h))
	for i, m := range h {
		if m == 0 {
			x[i].lo = int32(i)
			continue
		}
		if uint64(m)*uint64(m) > uint64(linearMax) {
			return nil, ErrMergeLimit
		}
		z.BeforeWidth = max(z.BeforeWidth, m)
		z.BeforeSplits += levelCost(m, m)
		u := safeJoinNode{p: 1, first: -1}
		child := int32(i) - 1
		for j := m - 1; j >= 0; j-- {
			v := &x[child]
			var left, right int32
			if j > 0 {
				left = 1
			}
			if j+1 < m {
				right = 1
			}
			u.a = max(u.a, v.a+right)
			u.b = max(u.b, v.b+left)
			if v.p > 0 {
				u.p = max(u.p, v.p+left+right)
			}
			v.next = u.first
			u.first = child
			child = v.lo - 1
		}
		u.lo = child + 1
		x[i] = u
	}
	return x, nil
}

// Source sequence h[lo:hi]. If wrap is nonzero, append one parent
// over that many consecutive siblings. No materialization until accepted.
type safeJoinPart struct {
	lo, hi, first, wrap, p int32
}

func (x safeJoinIndex) whole(i int32) safeJoinPart {
	return safeJoinPart{lo: x[i].lo, hi: i + 1, p: x[i].p}
}

func (x safeJoinIndex) bundle(first, last, count int32) safeJoinPart {
	if count == 1 {
		return x.whole(first)
	}
	p := int32(1)
	for i := first; ; i = x[i].next {
		if x[i].p > 0 {
			add := int32(1)
			if i != first && i != last {
				add = 2
			}
			p = max(p, x[i].p+add)
		}
		if i == last {
			break
		}
	}
	return safeJoinPart{lo: x[first].lo, hi: last + 1, first: first, wrap: count, p: p}
}

type safeJoinFrame struct {
	child, floor, slot int32
	first, last, count int32
}

// Expand a+b>N. A child with a+b>=N owns [N-b,a]. For each smaller
// child take max(parent's N-b, child's a, 1+all earlier a's).
// Low siblings at the same position share a new parent.
func (x safeJoinIndex) diagonal(h MergeHierarchy, N int32) ([]safeJoinPart, bool) {
	var parts []safeJoinPart
	var stack []safeJoinFrame
	onlyBinary := true
	open := func(i int32) {
		if h[i] != 2 {
			onlyBinary = false
		}
		stack = append(stack, safeJoinFrame{child: x[i].first, floor: N - x[i].b})
	}
	flush := func(f *safeJoinFrame) {
		if f.count != 0 {
			parts = append(parts, x.bundle(f.first, f.last, f.count))
			f.count = 0
		}
	}
	open(int32(len(x) - 1))
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		i := f.child
		if i < 0 {
			flush(f)
			stack = stack[:len(stack)-1]
			continue
		}
		v := x[i]
		slot := max(f.floor, v.a)
		f.floor = max(f.floor, v.a+1)
		f.child = v.next
		if v.a+v.b >= N {
			flush(f)
			if v.a+v.b == N {
				parts = append(parts, x.whole(i))
			} else {
				open(i)
			}
			continue
		}
		if slot != f.slot {
			flush(f)
		}
		if f.count == 0 {
			f.first = i
			f.slot = slot
		}
		f.last = i
		f.count++
	}
	return parts, onlyBinary
}
