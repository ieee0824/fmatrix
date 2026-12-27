//go:build arm.6 && armprobe && indexprobe && code16probe && cutsprobe && !recutprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 83456

// Keep the same interface as PrepareCut. Passing between two distinct
// interfaces requires runtime.typeAssert, unavailable in this guest.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.ColumnCutNames) {
		return plans, false
	}
	before := allocated()
	start()
	if id == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareCut(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	route, width := 0, 0
	if q, ok := p.(*indexpanel.CutPlan); ok {
		route = int(q.Route())
		width = q.Width()
	}
	put(0)
	put(allocated() - before)
	put(uint32(route))
	put(uint32(width))
	put(0)
	return plans, true
}
