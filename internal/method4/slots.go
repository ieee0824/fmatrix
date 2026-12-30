//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && !purego

package method4

import "fmatrix/internal/indexpanel"

var SlotsNames = [...]string{"direct-or-csr", "word-rot", "track", "word", "turn", "wide", "word-src", "word-sum", "word-dag", "turn-src", "turn-sum", "turn-dag", "wide-src", "wide-sum", "wide-dag", "copydag"}

func PrepareSlots(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(SlotsNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareRegscan([...]int{0, 7, 4, 13, 14, 15}[id], a, m, k)
	}
	if id == 15 {
		id = 8
	}
	mode := [...]indexpanel.RegScanMode{indexpanel.RegWord, indexpanel.RegTurn, indexpanel.RegWide}[(id-6)/3]
	return indexpanel.PackSlots(a, m, k, mode, (id-6)%3)
}
