//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && pitchprobe && stripsprobe && !radiiprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && !hingeprobe && octetprobe && arborprobe && biasprobe && tilesprobe && quadsprobe && sproutprobe && ribbonprobe && claspprobe && reedprobe && threadprobe && pairs512probe && transferprobe && tritprobe && spliceprobe && bookprobe && grayprobe && narrowprobe && unfoldprobe && emitprobe && reclaimprobe && !censusprobe && !onecolprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"unsafe"
)

const maxIndexRows = 4096

var tritChecked bool

func prepareIndexPlans(a []int8, m, k int, h []uint32, at int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	size := int(h[4])
	if k != 128 || m < 1 || m > maxIndexRows || size < 320 || size > 1<<20 || at+(size+3)/4 > len(h) || h[5] != 0 || id < 0 || id >= inputMethods() {
		return plans, false
	}
	if !tritChecked {
		if !extraKernelCheck() || !indexpanel.CheckTritByteBookARM() ||
			!indexpanel.CheckTritEscapeARM() || !indexpanel.CheckTritFiveARM() ||
			!indexpanel.CheckTritMaskARM() || !indexpanel.CheckTritSkipARM() ||
			!indexpanel.CheckTritWalkARM() || !indexpanel.CheckTritDigitsARM() ||
			!indexpanel.CheckTritBuildARM() || !indexpanel.CheckTritTableARM() || !indexpanel.CheckTritRawARM() ||
			!indexpanel.CheckTritSplitARM() || !indexpanel.CheckTritHalfARM() || !indexpanel.CheckTritRouteARM() {
			return plans, false
		}
		tritChecked = true
	}
	reset()
	hints := unsafe.Slice((*byte)(unsafe.Pointer(&h[at])), size)
	before := allocated()
	start()
	// As in corpus128, the prepared dense plan owns its input.
	if id == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := prepareBytePlans(id, a, m, k, hints)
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
