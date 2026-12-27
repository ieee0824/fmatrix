//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && elevenprobe && !orderprobe && !nestedprobe

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 65536

// Run each constructor from the same initial arena and measure exactly
// one reduction for each input. No table or row allocation is reused.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || h[7] > 4 {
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
		plans[0], err = indexpanel.PackQuota(cols, m, k, 16, 6)
		end()
	case 1:
		start()
		plans[0], err = indexpanel.PackQuotaLocal(cols, m, k, 16)
		end()
	case 2:
		start()
		plans[0], err = indexpanel.PackEleven(cols, m, k, 16)
		end()
	case 3:
		start()
		plans[0], err = indexpanel.DirectPositions16(cols, m, k, 16)
		end()
	case 4:
		start()
		plans[0], err = indexpanel.PackQuota(cols, m, k, 16, 5)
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
