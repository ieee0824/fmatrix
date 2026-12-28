//go:build arm.6 && armprobe && indexprobe && onecolprobe && signbandsprobe && passesprobe && !seamsprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 4096

var passesChecked bool

func prepareIndexPlans(a []int8, m, k int, h []uint32, at int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || m < 1 || m > maxIndexRows || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.PassesNames) {
		return plans, false
	}
	if !passesChecked {
		if !indexpanel.CheckTritSignsARM() || !indexpanel.CheckSignPassesARM() {
			return plans, false
		}
		passesChecked = true
	}
	reset()
	before := allocated()
	start()
	p, err := method4.PreparePasses(id, a, m, k)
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
