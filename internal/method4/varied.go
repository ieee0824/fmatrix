//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe && variedprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var VariedNames = [...]string{"direct-or-csr", "word-rot", "track", "word", "wide", "keep", "profit", "rank", "top1", "top2", "top3", "top4", "raw2", "cycle", "rank-cycle", "twice", "limit3", "limit4", "copy2"}

func PrepareVaried(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(VariedNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	if id == 4 {
		// The alternative issue orders do not cover all groups.
		return PrepareRegscan(15, a, m, k)
	}
	if id < 7 {
		return PrepareNine([...]int{0, 1, 2, 3, 5, 6, 8}[id], a, m, k)
	}
	if id == 16 || id == 17 {
		return indexpanel.PackVaried(a, m, k, 16, id-13)
	}
	modes := [...]indexpanel.ShadeMode{
		indexpanel.ShadeRank, indexpanel.ShadeOne, indexpanel.ShadeTwo,
		indexpanel.ShadeThree, indexpanel.ShadeFour, indexpanel.ShadeRawTwo,
		indexpanel.ShadeCycle, indexpanel.ShadeRankCycle, indexpanel.ShadeTwice,
		11: indexpanel.ShadeTwo,
	}
	return indexpanel.PackShadeRelay(a, m, k, 16, modes[id-7])
}
