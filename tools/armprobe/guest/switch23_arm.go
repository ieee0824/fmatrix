//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && !switch23intoprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 16384

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.Switch23Names) {
		return plans, false
	}
	before := allocated()
	start()
	if id == 0 && k%16 == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareSwitch23(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	put(0)
	put(allocated() - before)
	var hash, runs, body uint32
	if id >= 6 {
		hash, runs, body = p.(*indexpanel.Switch23Plan).Audit23()
	}
	put(hash)
	put(runs)
	put(body)
	return plans, true
}
