//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var RegscanNames = [...]string{"direct-or-csr", "fast4", "rot8", "peel16", "track", "word4", "word8", "word-rot", "prefix16", "live", "original", "bytes", "pad", "word", "turn", "wide", "copyturn"}

func PrepareRegscan(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(RegscanNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	switch id {
	case 0, 1, 2, 3, 5, 6, 7:
		return PrepareShorten(id, a, m, k)
	case 4:
		return PrepareShorten(14, a, m, k)
	case 8:
		return PrepareShorten(11, a, m, k)
	case 9:
		return PreparePeel(4, a, m, k)
	}
	mode := [...]indexpanel.RegScanMode{
		10: indexpanel.RegOriginal, 11: indexpanel.RegByte, 12: indexpanel.RegPad,
		13: indexpanel.RegWord, 14: indexpanel.RegTurn, 15: indexpanel.RegWide, 16: indexpanel.RegTurn,
	}[id]
	return indexpanel.PackRegPrefix(a, m, k, 16, mode)
}
