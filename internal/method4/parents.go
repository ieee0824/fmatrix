//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && parentsprobe && !purego

package method4

import (
	"fmatrix/internal/coindex"
	"fmatrix/internal/indexpanel"
)

var ParentsNames = [...]string{"near", "plain", "prev", "one", "two"}

func PrepareParents(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ParentsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id == 0 {
		return PrepareFrontier(3, a, m, k)
	}
	p, err := indexpanel.PackParents(a, m, k, coindex.ParentRule(id-1))
	if err != nil {
		return nil, err
	}
	return p, nil
}
