//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var GapNames = [...]string{"direct-or-csr", "word-rot", "track", "word", "wide", "wide-dag", "profit", "pipe", "zero", "front", "middle", "back", "auto", "ranked", "middle-rank", "copyauto"}

func PrepareGap(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(GapNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	if id < 9 {
		return PrepareNine([...]int{0, 1, 2, 3, 4, 5, 8, 13, 16}[id], a, m, k)
	}
	places := [...]indexpanel.GapPlace{indexpanel.GapFront, indexpanel.GapMiddle, indexpanel.GapBack, indexpanel.GapAuto, indexpanel.GapFront, indexpanel.GapMiddle, indexpanel.GapAuto}
	return indexpanel.PackGap(a, m, k, 16, places[id-9], id == 13 || id == 14)
}
