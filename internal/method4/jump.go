//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var JumpNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "small", "word4", "word8", "word-rot", "meet", "blocks", "gaps", "jump", "writer", "batched", "fused", "copyfused"}

func PrepareJump(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(JumpNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3:
		return PreparePanel32(id, a, m, k)
	case 4, 5, 6, 7:
		return PreparePanel32(id+6, a, m, k)
	case 8, 9, 10, 11:
		return indexpanel.PackJump(a, m, k, 16, id&1 != 0, id&2 != 0)
	default:
		return indexpanel.PackJumpWords(a, m, k, 16, id == 12, id >= 13, id >= 14)
	}
}
