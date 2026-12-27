//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && anchorprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var AnchorNames = [...]string{"direct-or-csr", "rot8", "live", "prefix0", "peel0", "fixed8", "full", "dense"}

func PrepareAnchor(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(AnchorNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 5 {
		return PreparePeel([...]int{0, 2, 4, 6, 8}[id], a, m, k)
	}
	p, _, err := indexpanel.PackAnchor(a, m, k, indexpanel.AnchorMode(id-5))
	if err != nil {
		return nil, err
	}
	return p, nil
}
