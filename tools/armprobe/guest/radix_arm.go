//go:build arm.6 && armprobe && indexprobe && code16probe && recutprobe && radixprobe && !foldprobe && !raggedprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 12960

// Keep the same interface as PrepareRadix. Passing between two distinct
// interfaces requires runtime.typeAssert, unavailable in this guest.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k < 1 || k > 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.RadixNames) {
		return plans, false
	}
	before := allocated()
	start()
	if id == 0 && k%16 == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareRadix(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	route, width := 0, 0
	if q, ok := p.(*indexpanel.CartesianPlan); ok && q.Encoded() {
		route = 1
	}
	if q, ok := p.(*indexpanel.DigitPlan); ok && q.Encoded() {
		route = 1
		width = q.Span() + m/q.Span()
	}
	if q, ok := p.(*indexpanel.AxisPlan); ok && q.Encoded() {
		route = 1
		width = q.Span() + m/q.Span()
	}
	if q, ok := p.(*indexpanel.FastAxisPlan); ok && (*indexpanel.AxisPlan)(q).Encoded() {
		route = 1
		span := (*indexpanel.AxisPlan)(q).Span()
		width = span + m/span
	}
	if q, ok := p.(*indexpanel.RadixPlan); ok && q.Encoded() {
		route = 1
		width = q.Span() + m/q.Span()
	}
	put(0)
	put(allocated() - before)
	put(uint32(route))
	put(uint32(width))
	put(0)
	return plans, true
}
