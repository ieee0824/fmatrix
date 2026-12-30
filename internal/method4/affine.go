//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var AffineNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "small", "word4", "word8", "word-rot", "batched", "near", "offset", "translated", "rapid", "scalar", "copyrapid", "stationary"}

func PrepareAffine(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(AffineNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3, 4, 5, 6, 7:
		return PrepareJump(id, a, m, k)
	case 8:
		return PrepareJump(13, a, m, k)
	case 9:
		return PrepareSplitvote(12, a, m, k)
	default:
		// offset/translated differ only by address re-centering.
		// rapid uses batched classification, scalar omits native scatters.
		return indexpanel.PackAffine(a, m, k, 16, id != 10 && id != 15, id >= 12, id == 13)
	}
}
