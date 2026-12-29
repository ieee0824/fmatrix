//go:build arm.6 && armprobe && shift48probe && trifoldprobe && signmirrorprobe && bytepassesprobe && indexprobe && onecolprobe && signbandsprobe && lanesprobe && seamsprobe && passesprobe && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

const maxIndexRows = 4096

var shift48Checked bool

func prepareIndexPlans(a []int8, m, k int, h []uint32, at int) ([1]method4.Plan, bool) {
	var plans [1]method4.Plan
	id := int(h[7])
	if k != 128 || m < 1 || m > maxIndexRows || h[4] != 0 || h[5] != 0 || id < 0 || id >= len(method4.Shift48Names) {
		return plans, false
	}
	if !shift48Checked {
		if !indexpanel.CheckTritSignsARM() || !indexpanel.CheckSignPassesARM() || !indexpanel.CheckSignSeamsARM() || !indexpanel.CheckSignLanesARM() || !indexpanel.CheckSignOctetsARM() || !indexpanel.CheckSignMirrorARM() || !indexpanel.CheckSignTrifoldARM() || !indexpanel.CheckSignShift48ARM() {
			return plans, false
		}
		shift48Checked = true
	}
	reset()
	before := allocated()
	start()
	p, err := method4.PrepareShift48(id, a, m, k)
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
