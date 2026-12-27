//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var PeelNames = [...]string{"direct-or-csr", "fast4", "rot8", "guard", "live", "long", "prefix0", "prefix16", "peel0", "peel16"}

func PreparePeel(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PeelNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareSuffixes([...]int{0, 1, 2, 5, 8, 9}[id], a, m, k)
	}
	p, err := indexpanel.PackPeel(a, m, k, 16*(id%2), id >= 8)
	if err != nil {
		return nil, err
	}
	return p, nil
}
