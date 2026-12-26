//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && !hotprobe && !jointprobe

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 65536

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([5]indexpanel.Product, bool) {
	var plans [5]indexpanel.Product
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || h[7] != 0 {
		return plans, false
	}
	cols := make([]byte, 0, m*16)
	for i := range m {
		for j, x := range a[i*k : (i+1)*k] {
			if x == 1 {
				cols = append(cols, byte(j))
			} else if x != 0 {
				return plans, false
			}
		}
		if len(cols) != 16*(i+1) {
			return plans, false
		}
	}
	// Build in the same order on both boots. Vary the subsequent products.
	for j := range plans {
		var err error
		var matched *indexpanel.Matched
		before := allocated()
		start()
		switch j {
		case 0:
			plans[j], err = indexpanel.DirectPositions(cols, m, k, 16)
		case 1:
			plans[j], err = indexpanel.DirectPositions16(cols, m, k, 16)
		case 2:
			matched, err = indexpanel.PackMatched(cols, m, k, 16, indexpanel.MatchRows)
			plans[j] = matched
		default:
			plans[j], err = indexpanel.PackQuota(cols, m, k, 16, j+2)
		}
		end()
		if err != nil {
			return plans, false
		}
		spills := 0
		if matched != nil {
			spills = matched.Spills()
		}
		put(uint32(j))
		put(allocated() - before)
		put(uint32(spills))
		put(0)
		put(0)
	}
	clear(cols)
	return plans, true
}
