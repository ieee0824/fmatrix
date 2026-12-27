//go:build arm.6 && armprobe && paintprobe && digitprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var HingeNames = [...]string{
	"direct-or-csr", "fast4", "fast8", "rot8", "fast-tight", "fast-pair", "match",
	"room", "fixed", "fit", "byte", "join",
}

func PrepareHinge(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(HingeNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 7 {
		name := HingeNames[id]
		for j, s := range TwinsNames {
			if name == s {
				return PrepareTwins(j, a, m, k)
			}
		}
		for j, s := range RotorNames {
			if name == s {
				return PrepareRotor(j, a, m, k)
			}
		}
		return nil, indexpanel.ErrShape
	}
	p, e := indexpanel.PackHinge(a, m, k, indexpanel.HingeMode(id-7))
	if e != nil {
		return nil, e
	}
	return p, nil
}
