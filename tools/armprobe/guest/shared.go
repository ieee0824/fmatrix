//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/colpair"
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

const sharedMode = 1 << 16

func sharedProduct(a, b []int8, want []int32, mode uint32) bool {
	if mode > uint32(colpair.Refine) {
		return false
	}
	m, k := len(want), len(b)
	reset()
	start()
	left, err := blockdot.PackShared(a, m, k, colpair.Order(mode))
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

// The gather loop must sign-extend each possible pair of bytes. With
// the maximum odd width the final high half is padding. A second shift
// takes the four final pair values through the assembly loop too.
func sharedDomain() bool {
	const k = 131071
	a := region[int8](workAddr+1<<20, k)
	x := region[int8](workAddr+2<<20, k)
	dst := region[int32](outputAddr, 1)
	for j := range a {
		a[j] = int8(j*13) | 1
	}
	reset()
	left, err := blockdot.PackShared(a, 1, k, colpair.Adjacent)
	if err != nil || left.WorkLen() != 65536 || left.Records() != 65536 {
		return false
	}
	buf := region[uint32](workAddr, 65537)
	for s := range 2 {
		var answer int32
		for j := range x {
			x[j] = int8(((j/2 + s*257) & 65535) >> (8 * (j % 2)))
			answer += int32(a[j]) * int32(x[j])
		}
		buf[65536] = 0x5aa55aa5
		if left.Right(x, buf) != nil || left.Mul(dst, buf) != nil || buf[65536] != 0x5aa55aa5 || dst[0] != answer {
			return false
		}
		for i, w := range buf[:65536] {
			if int16(w) != int16(x[2*i]) || i < 65535 && int16(w>>16) != int16(x[2*i+1]) || i == 65535 && w>>16 != 0 {
				return false
			}
		}
	}
	return true
}
