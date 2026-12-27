//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && parentsprobe && warmprobe && bucketsprobe && !purego

package method4

import (
	"fmatrix/internal/coindex"
	"fmatrix/internal/indexpanel"
)

var BucketsNames = [...]string{"plain", "two", "z1", "z3", "cut1", "cut3", "ord3"}

func PrepareBuckets(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(BucketsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 2 {
		return PrepareWarm(id, a, m, k)
	}
	p, err := indexpanel.PackBuckets(a, m, k, coindex.BucketRule(id-2))
	if err != nil {
		return nil, err
	}
	return p, nil
}
