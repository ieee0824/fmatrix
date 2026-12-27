//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe)

package indexpanel

import "fmatrix/internal/coindex"

// PackFrontier projects representatives without changing the exact
// objective or emitted dictionaries. batch shares one axis scan.
func PackFrontier(a []int8, m, k int, batch bool) (*WidePlan, error) {
	if k%8 != 0 {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	p, _, ok := coindex.SolveFrontier(src.rows, n, coindex.Operations, batch)
	if !ok {
		return nil, ErrShape
	}
	return emitWide(src.rows, m, k, ids[:n], p)
}
