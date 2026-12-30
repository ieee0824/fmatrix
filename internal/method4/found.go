//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var FoundNames = [...]string{"raw4", "peel16", "known2", "walsh2", "matched", "scalar", "found", "copyfound"}

func PrepareFound(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(FoundNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareGrid([...]int{9, 8, 10, 11}[id], a, m, k)
	}
	if id == 4 {
		p, e := indexpanel.PackFoundDirect(a, m, k, 16)
		if e != nil {
			return nil, e
		}
		return p, nil
	}
	var p *indexpanel.FoundWalshPlan
	var e error
	if id == 5 {
		p, e = indexpanel.PackFoundScalar(a, m, k, 16)
	} else {
		p, e = indexpanel.PackFoundWalsh(a, m, k, 16)
	}
	if e != nil || !p.Transformed() {
		return nil, indexpanel.ErrShape
	}
	return p, nil
}
