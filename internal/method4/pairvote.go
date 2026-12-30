//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var PairvoteNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "packed", "small", "word4", "word8", "word-rot", "vote1", "vote7", "vote73", "retry", "copyvote"}

func PreparePairvote(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PairvoteNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3:
		return PreparePanel32(id, a, m, k)
	case 4:
		return PreparePanel32(8, a, m, k)
	case 5, 6, 7, 8:
		return PreparePanel32(id+5, a, m, k)
	case 9:
		return indexpanel.PackPairVote(a, m, k, 16, 1, false)
	case 10:
		return indexpanel.PackPairVote(a, m, k, 16, 7, false)
	default:
		return indexpanel.PackPairVote(a, m, k, 16, 73, id == 12)
	}
}
