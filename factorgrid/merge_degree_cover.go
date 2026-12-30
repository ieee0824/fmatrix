package factorgrid

// MergeHierarchy describes an ordered hierarchy in postorder. Each 0 pushes
// the next active leaf. A degree b >= 2 replaces the last b subtrees with
// their parent, preserving their left-to-right order. The empty hierarchy
// represents zero leaves. Unary nodes must be contracted before encoding.
type MergeHierarchy []int

// MergeDegreeDesign attains the minimum worst reverse addition ratio
// among ordered hierarchies with a prescribed maximum group degree.
// Each group can choose its own ordered binary refinement after seeing
// the matrix. Cover is 1 by convention for an empty hierarchy.
type MergeDegreeDesign struct {
	Hierarchy MergeHierarchy
	Cover     int
}

// MergeDegreeCoverRatio returns the optimal worst reverse addition ratio
// without materializing a hierarchy. It accepts any nonnegative active and
// maxDegree >= 2, including counts beyond the compiler's physical limit.
// Time O(log(active+2)), space O(1).
func MergeDegreeCoverRatio(active, maxDegree int) (int, error) {
	if active < 0 || maxDegree < 2 {
		return 0, ErrShape
	}
	return degreeCoverRatio(active, maxDegree), nil
}

// The largest admissible leaf count at ratio w is A[w+1]-2, where
// A[0]=1, A[1]=2 and A[i+1]=2*A[i]+(b-2)*A[i-1]. Compare to the target
// before either operation can overflow, even at the largest signed int.
func degreeCoverRatio(d, b int) int {
	target, z := uint64(d)+2, uint64(b-2)
	x, y := uint64(1), uint64(2)
	for w := 1; ; w++ {
		if y >= (target+1)/2 || z != 0 && x > (target-2*y-1)/z {
			return w
		}
		x, y = y, 2*y+z*x
	}
}

// DesignMergeDegreeCover chooses a hierarchy from the active leaf count
// alone. Among designs with the optimal Cover it minimizes the largest
// degree actually used. This is a degree constraint, not a bound on the
// sum of local split costs or a check of compiler resource limits.
// active must fit the physical size limit and maxDegree must be at least
// two. Time O(active+1), auxiliary space O(log(active+2)) beyond the result.
// See docs/MERGE_DEGREE_COVER.md.
func DesignMergeDegreeCover(active, maxDegree int) (MergeDegreeDesign, error) {
	if active < 0 || active > linearMax || maxDegree < 2 {
		return MergeDegreeDesign{}, ErrShape
	}
	if active == 0 {
		return MergeDegreeDesign{Cover: 1}, nil
	}
	if active == 1 {
		return MergeDegreeDesign{Hierarchy: MergeHierarchy{0}, Cover: 1}, nil
	}

	// Resolve ties by peak degree. This avoids unnecessarily wide local
	// tables on plateaus of the optimum. No degree can exceed active.
	lo, hi := 2, min(active, maxDegree)
	w := degreeCoverRatio(active, hi)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if degreeCoverRatio(active, mid) == w {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	b := lo

	// Generate only the first active leaves of a maximum-capacity tree.
	// p and s bound proper prefix and suffix covers. Every descent decreases
	// p+s. Any suppressed unary nodes lie on the very last visited path.
	h := make(MergeHierarchy, 0, 2*active-1)
	left := active
	var visit func(int, int)
	visit = func(p, s int) {
		if p == 0 || s == 0 || left == 1 {
			h = append(h, 0)
			left--
			return
		}
		count := 1
		if p+s > w+1 {
			// Cut the diagonal sum in two, giving its high indices to
			// the first child. Both children have positive capacity.
			y := (w - s + p) / 2
			visit(p, w-y)
			if left > 0 {
				visit(y, s)
				count++
			}
		} else {
			// The horizontal, diagonal and vertical Delannoy steps.
			visit(p, s-1)
			for count < b-1 && left > 0 {
				visit(p-1, s-1)
				count++
			}
			if left > 0 {
				visit(p-1, s)
				count++
			}
		}
		if count >= 2 {
			h = append(h, count)
		}
	}
	visit(w, w)
	return MergeDegreeDesign{Hierarchy: h, Cover: w}, nil
}

// MergeHierarchyTransposeRatio checks the postorder encoding and returns
// the sharp worst reverse ratio for this specific hierarchy, with arbitrary
// ordered refinements inside its groups. Zero or one leaf gives 1. The
// input slice is not modified. Time is linear in its length, with space
// proportional to the peak number of pending subtrees.
func MergeHierarchyTransposeRatio(active int, hierarchy MergeHierarchy) (int, error) {
	if active < 0 || active > linearMax {
		return 0, ErrShape
	}
	if active == 0 && len(hierarchy) == 0 {
		return 1, nil
	}
	if len(hierarchy) < active || len(hierarchy) > 2*active-1 {
		return 0, ErrShape
	}
	var stack []coverShape
	leaves := 0
	for _, b := range hierarchy {
		if b == 0 {
			leaves++
			if leaves > active {
				return 0, ErrShape
			}
			stack = append(stack, coverShape{any: 1})
			continue
		}
		if b < 2 || b > len(stack) {
			return 0, ErrShape
		}
		start := len(stack) - b
		v := degreeCoverGroup(stack[start:])
		stack = append(stack[:start], v)
	}
	if leaves != active || len(stack) != 1 {
		return 0, ErrShape
	}
	return stack[0].any, nil
}

// The left endpoint of a two-ended interval is either in the preceding
// child, or separated by a nonempty run of complete children costing 1.
// Suffix/prefix zero denotes an absent proper interval. Terms involving
// one such zero are already bounded by the parent's prefix or suffix.
func degreeCoverGroup(children []coverShape) coverShape {
	var v coverShape
	prev, older := 0, 0
	for i, child := range children {
		p, s := child.prefix, child.suffix
		v.any = max(v.any, child.any)
		if i > 0 {
			v.any = max(v.any, prev+p)
			if i > 1 {
				v.any = max(v.any, older+p+1)
			}
			p++
		}
		if i+1 < len(children) {
			s++
		}
		v.prefix = max(v.prefix, p)
		v.suffix = max(v.suffix, s)
		older, prev = max(older, prev), child.suffix
	}
	v.any = max(v.any, v.prefix, v.suffix)
	return v
}
