//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

const bandMode = 1 << 15

func bandProduct(a, b []int8, want []int32, mode uint32) bool {
	m, k := len(want), len(b)
	heights := [...]int{0, m, 4, 16, 64}
	if mode >= uint32(2*len(heights)) {
		return false
	}
	h := heights[mode/2]
	signed := mode&1 != 0
	reset()
	start()
	left, err := blockdot.PackBands(a, m, k, signed, h)
	end()
	if err != nil || 4*(left.WorkLen()+1) > wire.MaxWork {
		return false
	}
	put(uint32(left.Bytes()))
	put(uint32(4 * left.WorkLen()))
	put(uint32(left.Count()))
	put(uint32(left.Shared()))
	put(uint32(left.Stored()))
	put(allocated())
	work := left.WorkLen()
	buf := region[uint32](workAddr, work+1)
	dst := region[int32](outputAddr, m+1)
	for i := range dst {
		dst[i] = 0x5aa55aa5
	}
	for i := range buf {
		buf[i] = 0xa5a5a5a5
	}
	before := allocated()
	// The complete right gather is charged inside the product. Keep
	// an empty right marker like CSR so the same receiver can be used.
	start()
	end()
	start()
	err = left.Mul(dst[:m:m], b, buf[:work:work])
	end()
	if err != nil || before != allocated() || dst[m] != 0x5aa55aa5 || buf[work] != 0xa5a5a5a5 {
		return false
	}
	for i, v := range want {
		if v != dst[i] {
			put(uint32(i + 1))
			put(uint32(dst[i]))
			return false
		}
	}
	put(0)
	return true
}
