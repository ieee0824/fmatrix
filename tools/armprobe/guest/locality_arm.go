//go:build arm.6 && armprobe && columns && indexprobe && !purego && groupprobe && colorprobe && matchprobe && quotaprobe && hotprobe && !elevenprobe

package main

import "fmatrix/internal/indexpanel"

const maxIndexRows = 65536

// Only one plan per boot and case. Both constructors put their three
// words per row at the same address in a freshly rewound arena.
func prepareIndexPlans(a []int8, m, k int, h []uint32, _ int) ([1]indexpanel.Product, bool) {
	var plans [1]indexpanel.Product
	if k != 128 || h[4] != 0 || h[5] != 0 || h[6] != 16 || h[7] > 1 {
		return plans, false
	}
	cols := make([]byte, 0, m*16)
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
	before := allocated()
	var err error
	if h[7] == 0 {
		start()
		plans[0], err = indexpanel.PackQuota(cols, m, k, 16, 6)
		end()
	} else {
		start()
		plans[0], err = indexpanel.PackQuotaLocal(cols, m, k, 16)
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
