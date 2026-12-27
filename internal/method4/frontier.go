//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var FrontierNames = [...]string{"active3", "gain", "wide", "near", "batch"}

func PrepareFrontier(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(FrontierNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0:
		return PrepareWidekeys(3, a, m, k)
	case 1:
		return PreparePairtrap(4, a, m, k)
	case 2:
		return PrepareWidekeys(6, a, m, k)
	}
	p, err := indexpanel.PackFrontier(a, m, k, id == 4)
	if err != nil {
		return nil, err
	}
	return p, nil
}
