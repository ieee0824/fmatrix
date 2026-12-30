package factorgrid

// MergeTierStats describes exact local searches in a fixed hierarchy.
// Width is the largest actual degree. ByLevel counts additions in
// construction order (before transposition). Factor bounds the total
// relative to unrestricted ordered trees in that direction. Symbols
// counts local nonzeros including repetitions. Rows counts only actual
// branch records, possibly multiple branches per original row. Splits
// budgets even empty groups. Degrees gives each level's maximum degree.
type MergeTierStats struct {
	Active, Width, Factor int
	Rows, Symbols         int
	Splits                uint64
	Degrees, ByLevel      []int
}

// Lift local cuts to physical boundaries, children first. The
// balanced fallback applies only where there are no local rows.
func emitTierCuts(priority []int, l tierLevel, i, q int, split []int, next int) int {
	var visit func(int, int)
	visit = func(lo, hi int) {
		if hi <= lo+1 {
			return
		}
		k := lo + (hi-lo)/2
		if split != nil {
			k = split[lo*q+hi-1]
		}
		visit(lo, k)
		visit(k, hi)
		priority[(i+k)*l.span] = next
		next++
	}
	visit(0, q)
	return next
}

// CompileMergeTiers repeatedly groups up to width consecutive active
// positions. Each group uses the minimum-addition ordered binary tree
// on its children. It emits one exact program for the original entries.
// For k active positions, s=len(terms), b=min(k,width), planning time
// is O(m+n+s+k*b²), space O(m+n+s+b²). Checks charges m+n+s plus
// the sum of (q³-q)/6 over groups of degree q. Width must be >=2.
func CompileMergeTiers(terms []MergeTerm, m, n, width int, opt MergeSearchOptions) (*MergeTree, MergeTierStats, error) {
	var z MergeTierStats
	if width < 2 {
		return nil, z, ErrShape
	}
	s, e := prepareMergeSearch(terms, m, n, opt)
	if e != nil {
		return nil, z, e
	}
	t, e := planTiers(s.k, width, s.room)
	if e != nil {
		return nil, z, e
	}
	return s.compileLevels(t)
}

func (s *mergeSearch) compileLevels(t tierLayout) (*MergeTree, MergeTierStats, error) {
	return s.finishTiers(s.tierOrder(t))
}

func (s *mergeSearch) finishTiers(priority []int, z MergeTierStats) (*MergeTree, MergeTierStats, error) {
	p, e := s.build(newMergeMax(priority))
	if e != nil {
		return nil, MergeTierStats{}, e
	}
	return p, z, nil
}

func (s *mergeSearch) tierOrder(t tierLayout) ([]int, MergeTierStats) {
	d := s.k
	z := MergeTierStats{Active: d, Width: t.width, Factor: t.bound, Splits: t.splits}
	if d == 0 {
		return nil, z
	}
	priority := make([]int, d)
	tape := t.tape(d, s.core)
	var local tierLocal
	next := 2 - d
	for _, l := range t.levels {
		sum := 0
		for i := 0; i < l.childCount; i += l.width {
			q := min(l.width, l.childCount-i)
			if q < 2 {
				continue
			}
			local.gather(&tape, s.core, l.span, l.width, l.first+i/l.width)
			split, cost := local.solve(&tape, q)
			sum += cost
			z.Rows += len(local.rows)
			z.Symbols += len(local.terms)
			next = emitTierCuts(priority, l, i, q, split, next)
		}
		z.Degrees = append(z.Degrees, l.width)
		z.ByLevel = append(z.ByLevel, sum)
	}
	if next != 1 {
		panic("incomplete hierarchy")
	}
	return priority, z
}
