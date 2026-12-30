//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var SplitvoteNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "packed", "small", "word4", "word8", "word-rot", "vote73", "learn", "window", "near", "copynear"}

func PrepareSplitvote(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(SplitvoteNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3, 4, 5, 6, 7, 8:
		return PreparePairvote(id, a, m, k)
	case 9:
		return PreparePairvote(11, a, m, k)
	default:
		return indexpanel.PackSplitVote(a, m, k, 16, id != 10, id >= 12)
	}
}
