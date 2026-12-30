//go:build arm.6 && armprobe && paintprobe && digitprobe && hopprobe && rotorprobe && hingeprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && octetprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe && variedprobe && ledgeprobe && a32probe && !purego

package method4

import "fmatrix/internal/indexpanel"

var LedgeNames = [...]string{"direct-or-csr", "word-rot", "track", "word", "wide", "keep", "profit", "rank", "top1", "top2", "top3", "top4", "raw2", "cycle", "gt8", "gt10", "gt12", "gt14", "gt16", "copy2"}

func PrepareLedge(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(LedgeNames) || k != 128 || m > 16384 {
		return nil, indexpanel.ErrShape
	}
	// Map the duplicate to the same entry before branching. Distinct
	// call sites would change the setup counter of the control.
	id = int([...]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 9}[id])
	if id < 14 {
		return PrepareVaried(id, a, m, k)
	}
	return indexpanel.PackLedge(a, m, k, 16, 8+2*(id-14))
}
