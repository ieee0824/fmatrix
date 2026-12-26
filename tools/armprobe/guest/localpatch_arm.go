//go:build arm.6 && armprobe && indexprobe && code16probe && suffixprobe && localpatchprobe && !purego

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 131101

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	id := h[7]
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] > 5 || id > 13 {
		return plans, false
	}
	before := allocated()
	var err error
	f, p, z := 0, 0, 0
	start()
	switch id {
	case 0:
		plans[0], err = indexpanel.PackCodeSlots(a, m, k)
	case 1:
		plans[0], err = indexpanel.PackCode16(a, m, k, indexpanel.CodeWide, m/4)
	case 2, 3, 4, 5:
		mode := [2]indexpanel.CodeMode{indexpanel.Code16Side, indexpanel.Code24}[id&1]
		kind := [2]indexpanel.SuffixMode{indexpanel.ReplaceFive, indexpanel.GapThree}[(id-2)/2]
		var s *indexpanel.SuffixPlan
		s, err = indexpanel.PackSuffix(a, m, k, mode, kind, m/4)
		if err == nil {
			plans[0] = s
			f, p, z = s.Counts()
		}
	default:
		mode := [2]indexpanel.CodeMode{indexpanel.Code16Side, indexpanel.Code24}[(id-6)/4]
		blocks := [4]int{0, 1, 2, 8}[(id-6)%4]
		var s *indexpanel.LocalPatchPlan
		s, err = indexpanel.PackLocalPatch(a, m, k, mode, blocks, m/4)
		if err == nil {
			plans[0] = s
			f, p = s.Counts()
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
