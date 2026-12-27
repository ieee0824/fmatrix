//go:build arm.6 && armprobe && indexprobe && digitprobe && paintprobe && pitchprobe && stripsprobe && radiiprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 16384

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.RadiiNames) {
		return plans, false
	}
	before := allocated()
	start()
	if id == 0 {
		a = append([]int8(nil), a...)
	}
	p, err := method4.PrepareRadii(id, a, m, k)
	end()
	if err != nil {
		return plans, false
	}
	plans[0] = p
	put(0)
	put(allocated() - before)
	// Return the exact 96 mask bits for independent verification, after
	// measuring setup and before either multiplication.
	var info [3]uint32
	if id >= 5 {
		q, ok := p.(*indexpanel.RadiusPlan)
		if !ok {
			return plans, false
		}
		for i, v := range q.Masks() {
			if v&3 != 0 {
				return plans, false
			}
			for j := range 6 {
				bit := i*6 + j
				info[bit/32] |= uint32((v>>(j+2))&1) << uint(bit%32)
			}
		}
	}
	for _, v := range info {
		put(v)
	}
	return plans, true
}
