//go:build arm.6 && armprobe && indexprobe && code16probe && suffixprobe && !localpatchprobe && !purego

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 131101

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	id := h[7]
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] > 5 || id > 11 {
		return plans, false
	}
	before := allocated()
	var err error
	f, p, z := 0, 0, 0
	start()
	if id == 0 {
		plans[0], err = indexpanel.PackCodeSlots(a, m, k)
	} else if id <= 3 {
		mode := [3]indexpanel.CodeMode{indexpanel.CodeWide, indexpanel.Code16Side, indexpanel.Code24}[id-1]
		var q *indexpanel.CodePlan
		q, err = indexpanel.PackCode16(a, m, k, mode, m/4)
		if err == nil {
			plans[0] = q
			f, p = q.Patches()
		}
	} else {
		mode := indexpanel.Code16Side
		if id%2 == 1 {
			mode = indexpanel.Code24
		}
		limit := m / 4
		if id >= 10 {
			limit = m
		}
		var q *indexpanel.SuffixPlan
		q, err = indexpanel.PackSuffix(a, m, k, mode, indexpanel.SuffixMode(min((id-4)/2, 2)), limit)
		if err == nil {
			plans[0] = q
			f, p, z = q.Counts()
		}
	}
	end()
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	put(uint32(f))
	put(uint32(p))
	put(uint32(z))
	return plans, true
}
