//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && nestedprobe && adjacentprobe && circleprobe && bandprobe && fragmentprobe && !fragmentcontrolprobe && !intervalprobe

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 65536

// Run each constructor from the same initial arena and measure exactly
// one reduction for each input. No table or row allocation is reused.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || h[7] > 5 {
		return plans, false
	}
	cols := make([]byte, 0, 16*m)
	for i := range m {
		for j, x := range a[i*k : i*k+k] {
			if x == 1 {
				cols = append(cols, byte(j))
			} else if x != 0 {
				return plans, false
			}
		}
		if len(cols) != (i+1)*16 {
			return plans, false
		}
	}
	var err error
	before := allocated()
	switch h[7] {
	case 0:
		start()
		plans[0], err = indexpanel.PackQuotaLocal(cols, m, k, 16)
		end()
	case 1:
		start()
		plans[0], err = indexpanel.PackCircle(cols, m, k, 16, false)
		end()
	case 2:
		start()
		plans[0], err = indexpanel.PackBands(cols, m, k, 16, indexpanel.BandRadius)
		end()
	default:
		width := 4 << (h[7] - 3)
		start()
		plans[0], err = indexpanel.PackFragments(cols, m, k, 16, width)
		end()
	}
	if err != nil {
		return plans, false
	}
	put(0)
	put(allocated() - before)
	put(0)
	put(0)
	put(0)
	clear(cols)
	return plans, true
}
