//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

const nearMode = 3 << 14

func nearProduct(a, b []int8, want []int32, mode uint32) bool {
	if mode == 0 || mode > 16 {
		return false
	}
	m, k := len(want), len(b)
	reset()
	start()
	left, err := blockdot.PackNear(a, m, k, int(mode))
	end()
	if err != nil || 4*(left.WorkLen()+1) > wire.MaxWork {
		return false
	}
	put(uint32(left.Bytes()))
	put(uint32(4 * left.WorkLen()))
	put(uint32(left.Records()))
	put(0)
	put(0xffffffff)
	put(allocated())
	work := left.WorkLen()
	buf := region[uint32](workAddr, work+1)
	dst := region[int32](outputAddr, m+1)
	for i := range dst {
		dst[i] = 0x5aa55aa5
	}
	for i := range buf {
		buf[i] = 0xaaaaaaaa
	}
	before := allocated()
	start()
	err = left.Right(b, buf[:work:work])
	end()
	if err != nil {
		return false
	}
	start()
	err = left.Mul(dst[:m:m], buf[:work:work])
	end()
	if err != nil || before != allocated() || dst[m] != 0x5aa55aa5 || buf[work] != 0xaaaaaaaa {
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
