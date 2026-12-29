//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var MendNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "found", "scalar", "mend", "copymend"}

func PrepareMend(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(MendNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareGrid([...]int{0, 1, 2, 8}[id], a, m, k)
	}
	if id == 4 {
		p, e := indexpanel.PackFoundWalsh(a, m, k, 16)
		if e != nil {
			return nil, e
		}
		return p, nil
	}
	if id == 5 {
		p, e := indexpanel.PackMendScalar(a, m, k, 16)
		if e != nil {
			return nil, e
		}
		return p, nil
	}
	p, e := indexpanel.PackMendWalsh(a, m, k, 16)
	if e != nil {
		return nil, e
	}
	return p, nil
}
