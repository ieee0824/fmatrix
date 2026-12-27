//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && parentsprobe && warmprobe && !purego

package method4

import (
	"fmatrix/internal/coindex"
	"fmatrix/internal/indexpanel"
)

var WarmNames = [...]string{"plain", "two", "all32", "top32", "all64", "top64", "mean32", "mean64"}

func PrepareWarm(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(WarmNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	p, err := indexpanel.PackWarm(a, m, k, coindex.WarmRule(id))
	if err != nil {
		return nil, err
	}
	return p, nil
}
