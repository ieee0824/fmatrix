//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && pitchprobe && stripsprobe && !radiiprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && !hingeprobe && octetprobe && braidprobe && !censusprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 16384

var checkedBraid bool

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.BraidNames) {
		return plans, false
	}
	if !checkedBraid {
		if !indexpanel.CheckBraidARM() {
			return plans, false
		}
		checkedBraid = true
	}
	before := allocated()
	start()
	// As in corpus128, the prepared dense plan owns its input.
	if id == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareBraid(id, a, m, k)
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
