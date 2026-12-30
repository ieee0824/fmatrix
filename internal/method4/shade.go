//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var ShadeNames = [...]string{"direct-or-csr", "wide-dag", "profit", "auto", "front", "middle", "rank", "top1", "top2", "top3", "top4", "raw2", "cycle", "rank-cycle", "twice", "copy2"}

func PrepareShade(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(ShadeNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareGap([...]int{0, 5, 6, 12, 9, 10}[id], a, m, k)
	}
	modes := [...]indexpanel.ShadeMode{
		indexpanel.ShadeRank, indexpanel.ShadeOne, indexpanel.ShadeTwo,
		indexpanel.ShadeThree, indexpanel.ShadeFour, indexpanel.ShadeRawTwo,
		indexpanel.ShadeCycle, indexpanel.ShadeRankCycle, indexpanel.ShadeTwice,
		indexpanel.ShadeTwo,
	}
	return indexpanel.PackShade(a, m, k, 16, modes[id-6])
}
