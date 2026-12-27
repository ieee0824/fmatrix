//go:build arm.6 && armprobe && indexprobe && code16probe && !suffixprobe && !cutsprobe && !purego

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 131101

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	id := h[7]
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] > 5 || id > 6 {
		return plans, false
	}
	before := allocated()
	var err error
	f, bad := 0, 0
	start()
	if id == 0 {
		plans[0], err = indexpanel.PackCodeSlots(a, m, k)
	} else {
		mode := [6]indexpanel.CodeMode{indexpanel.CodeWide, indexpanel.Code16Go, indexpanel.Code16, indexpanel.Code16Near, indexpanel.Code16Side, indexpanel.Code24}[id-1]
		var p *indexpanel.CodePlan
		p, err = indexpanel.PackCode16(a, m, k, mode, m/4)
		if err == nil {
			plans[0] = p
			f, bad = p.Patches()
		}
	}
	end()
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	put(uint32(f))
	put(uint32(bad))
	put(0)
	return plans, true
}
