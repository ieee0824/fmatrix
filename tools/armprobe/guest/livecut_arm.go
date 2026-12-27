//go:build arm.6 && armprobe && indexprobe && code16probe && recutprobe && livecutprobe && !cartesianprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 4099

// Keep the same interface as PrepareLiveCut. Passing between two distinct
// interfaces requires runtime.typeAssert, unavailable in this guest.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k < 1 || k > 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.LiveCutNames) {
		return plans, false
	}
	before := allocated()
	start()
	if id == 0 && k%16 == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareLiveCut(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	route, width, rules := 0, 0, 0
	if q, ok := p.(*indexpanel.RecutPlan); ok {
		if q.Encoded() {
			route = 1
		}
		rules = q.Rules()
		width = q.Width()
	}
	if q, ok := p.(*indexpanel.LiveCutPlan); ok {
		if q.Encoded() {
			route = 1
		}
		if q.Common() {
			route = 2
		}
		rules = q.Rules()
		width = q.Width()
	}
	put(0)
	put(allocated() - before)
	put(uint32(route))
	put(uint32(width))
	put(uint32(rules))
	return plans, true
}
