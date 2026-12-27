//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && parentsprobe && warmprobe && bucketsprobe)

package indexpanel

import "fmatrix/internal/coindex"

// PackBuckets uses exact small-bucket counts for the common row plan.
func PackBuckets(a []int8, m, k int, rule coindex.BucketRule) (*WidePlan, error) {
	if k%8 != 0 {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	p, _, ok := coindex.SolveBuckets(src.rows, n, coindex.Operations, rule)
	if !ok {
		return nil, ErrShape
	}
	return emitWide(src.rows, m, k, ids[:n], p)
}
