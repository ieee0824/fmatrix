//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe)

package indexpanel

import "fmatrix/internal/coindex"

// PackMerged uses irreversible merges to select groups. It writes the
// same format as PackWide so that only the choice of groups changes.
func PackMerged(a []int8, m, k int, rule coindex.MergeRule) (*WidePlan, error) {
	if k%8 != 0 || rule > coindex.MergeGuard {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	p, ok := coindex.MergeWide(src.rows, n, rule)
	if !ok {
		return nil, ErrShape
	}
	return emitWide(src.rows, m, k, ids[:n], p)
}
