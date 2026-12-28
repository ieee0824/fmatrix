//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && pitchprobe && stripsprobe && !radiiprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && !hingeprobe && octetprobe && arborprobe && biasprobe && tilesprobe && quadsprobe && sproutprobe && ribbonprobe && claspprobe && reedprobe && threadprobe && pairs512probe && transferprobe && !tritprobe && unfoldprobe && emitprobe && reclaimprobe && !censusprobe && !purego

package main

import (
	"fmatrix/internal/arbor"
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"unsafe"
)

const maxIndexRows = 16384

func prepareIndexPlans(a []int8, m, k int, h []uint32, at int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	size := int(h[4])
	if k != 128 || m < arbor.Size || size < arbor.Size*arbor.Choices+16 || size > 4<<20 || at+(size+3)/4 > len(h) || h[5] != 0 || id < 0 || id >= len(method4.TransferNames) {
		return plans, false
	}
	if !indexpanel.CheckEmitFourARM() || !indexpanel.CheckEmitHalfARM() || !indexpanel.CheckOctetARM() || !indexpanel.CheckTilesARM() || !indexpanel.CheckQuadsARM() || !indexpanel.CheckSproutARM() || !indexpanel.CheckRibbonARM() ||
		!indexpanel.CheckReedARM() || !indexpanel.CheckThreadARM() || !indexpanel.CheckHalf512ARM() ||
		!indexpanel.CheckFour512ARM() || !indexpanel.CheckBatch512ARM() || !indexpanel.CheckPairs512ARM() ||
		!indexpanel.CheckFourFast512ARM() || !indexpanel.CheckFourTopARM() || !indexpanel.CheckReclaimTableARM() || !indexpanel.CheckBatchFast512ARM() || !indexpanel.CheckHalfFast512ARM() {
		return plans, false
	}
	// The one-off scanner checks allocate scratch arrays. No references
	// escape them. Give every timed plan the same arena base.
	reset()
	recipes := unsafe.Slice((*byte)(unsafe.Pointer(&h[at])), size)
	before := allocated()
	start()
	// As in corpus128, the prepared dense plan owns its input.
	if id == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareTransfer(id, a, m, k, recipes)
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
