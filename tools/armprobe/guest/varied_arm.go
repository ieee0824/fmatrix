//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && pitchprobe && stripsprobe && !radiiprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && corpus128probe && widekeysprobe && pairtrapprobe && suffixesprobe && votesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe && variedprobe && !ledgeprobe && anchorprobe && tagsprobe && pathsprobe && frequentprobe && a32probe && !frontierprobe && !censusprobe && !purego

package main

import "fmatrix/internal/method4"

const maxIndexRows = 16384

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.VariedNames) {
		return plans, false
	}
	before := allocated()
	start()
	p, err := method4.PrepareVaried(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	put(0)
	put(allocated() - before)
	put(0)
	put(0)
	put(0)
	return plans, true
}
