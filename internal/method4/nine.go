//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var NineNames = [...]string{"direct-or-csr", "word-rot", "track", "word", "wide", "wide-dag", "keep", "events", "profit", "bundle", "row9", "triple", "double", "pipe", "mirror", "seed", "zero", "copypipe", "pipe-bundle", "zero-bundle"}

func PrepareNine(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(NineNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	if id < 6 {
		return PrepareSlots([...]int{0, 1, 2, 3, 5, 14}[id], a, m, k)
	}
	if id < 10 {
		return PrepareBundle([...]int{11, 12, 14, 18}[id-6], a, m, k)
	}
	modes := [...]indexpanel.NineMode{indexpanel.NineOrdinary, indexpanel.NineTriple,
		indexpanel.NineDouble, indexpanel.NinePipe, indexpanel.NineMirror, indexpanel.NineSeed, indexpanel.NineZero,
		indexpanel.NinePipe, indexpanel.NinePipe, indexpanel.NineZero}
	return indexpanel.PackNine(a, m, k, 16, id >= 18, modes[id-10])
}
