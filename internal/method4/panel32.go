//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var Panel32Names = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "mend", "panel", "folded", "prefix", "packed", "copypacked", "small", "word4", "word8", "word-rot"}

func PreparePanel32(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(Panel32Names) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3:
		return PrepareMend(id, a, m, k)
	case 4:
		return indexpanel.PackMendWalsh(a, m, k, 16)
	case 5, 6:
		return indexpanel.PackPanel32(a, m, k, 16, id == 6)
	case 7, 8, 9:
		return indexpanel.PackPanelPrefix(a, m, k, 16, id != 7, true)
	case 10:
		return indexpanel.PackPanelPrefix(a, m, k, 16, true, false)
	default:
		return PrepareOctets(id-5, a, m, k)
	}
}
