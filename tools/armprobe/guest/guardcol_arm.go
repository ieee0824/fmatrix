//go:build arm.6 && armprobe && indexprobe && onecolprobe && guardcolprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/tritdenseone"
	"fmatrix/internal/tritfew"
	"fmatrix/internal/tritone"
)

const maxIndexRows = 4096

var guardChecked bool

func prepareIndexPlans(a []int8, m, k int, h []uint32, at int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || m < 1 || m > maxIndexRows || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.GuardcolNames) {
		return plans, false
	}
	if !guardChecked {
		if !indexpanel.CheckTritRawOneARM() || !indexpanel.CheckTritRawARM() || !indexpanel.CheckTritFiveARM() ||
			!tritdenseone.CheckARM() || !tritone.CheckARM() || !tritfew.CheckARM() || !tritfew.CheckGuardARM() {
			return plans, false
		}
		guardChecked = true
	}
	reset()
	before := allocated()
	start()
	p, err := method4.PrepareGuardcol(id, a, m, k)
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
