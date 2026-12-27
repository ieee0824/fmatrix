//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && !stage23probe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 16384

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 6 || id >= len(method4.Switch23Names) {
		return plans, false
	}
	before := allocated()
	start()
	buf := make([]byte, indexpanel.Switch23Capacity(m))
	p, err := indexpanel.PackSwitch23Into(buf, a, m, k, indexpanel.Switch23Mode(id-6))
	plans[0] = &p
	end()
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	hash, runs, body := p.Audit23()
	put(hash)
	put(runs)
	put(body)
	return plans, true
}
