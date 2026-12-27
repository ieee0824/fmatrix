//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && !matchprobe && !statesprobe

package main

import "fmatrix/internal/indexpanel"

// No uint16 row IDs in this stream. The largest input has 67,557 rows.
const maxIndexRows = 70000

func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([3]indexpanel.Product, bool) {
	var plans [3]indexpanel.Product
	d := int(h[6])
	if h[4] != 0 || h[5] != 0 || d < 1 || d > k || k > 128 || h[7] != 0 {
		return plans, false
	}
	cols := make([]byte, 0, m*d)
	for i := range m {
		for j, x := range a[i*k : (i+1)*k] {
			if x == 1 {
				cols = append(cols, byte(j))
			} else if x != 0 {
				return plans, false
			}
		}
		if len(cols) != (i+1)*d {
			return plans, false
		}
	}
	// Keep allocation order fixed for identical addresses on both boots.
	for j := range plans {
		var stats indexpanel.Preparation
		var err error
		at := allocated()
		start()
		switch j {
		case 0:
			plans[j], err = indexpanel.DirectPositions(cols, m, k, d)
		case 1:
			plans[j], stats, err = indexpanel.PackPositions(cols, m, k, d)
		case 2:
			plans[j], stats, err = indexpanel.PackSpread(cols, m, k, d)
		}
		end()
		if err != nil {
			return plans, false
		}
		put(uint32(j))
		put(allocated() - at)
		put(uint32(stats.Added))
		put(uint32(stats.Panels))
		put(uint32(stats.Steps))
	}
	clear(cols)
	return plans, true
}
