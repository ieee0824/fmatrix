//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && parentsprobe)

package indexpanel

import "fmatrix/internal/coindex"

// PackWarm uses paid prefixes while sizing dictionaries.
func PackWarm(a []int8, m, k int, rule coindex.WarmRule) (*WidePlan, error) {
	if k%8 != 0 {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	p, _, ok := coindex.SolveWarm(src.rows, n, coindex.Operations, rule)
	if !ok {
		return nil, ErrShape
	}
	return emitWide(src.rows, m, k, ids[:n], p)
}

// PackParents applies row witnesses only while sizing dictionaries.
func PackParents(a []int8, m, k int, rule coindex.ParentRule) (*WidePlan, error) {
	if k%8 != 0 {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	p, _, ok := coindex.SolveParents(src.rows, n, coindex.Operations, rule)
	if !ok {
		return nil, ErrShape
	}
	return emitWide(src.rows, m, k, ids[:n], p)
}
