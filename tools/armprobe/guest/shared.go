//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/colpair"
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

const sharedMode = 1 << 16

func sharedProduct(a, b []int8, want []int32, mode uint32) bool {
	if mode >= 9 {
		return false
	}
	m, k := len(want), len(b)
	reset()
	var left *blockdot.Shared
	var err error
	slot, center := uint32(0), uint32(0xffffffff)
	if mode < 3 {
		start()
		left, err = blockdot.PackShared(a, m, k, colpair.Order(mode))
		end()
	} else {
		var f colpair.Fork
		order := colpair.Order(mode % 3)
		cost := colpair.Cost{Width: 1, Batch: 1, Item: 1}
		if mode >= 6 {
			cost = colpair.Cost{Width: 8, Batch: 35, Item: 7}
		}
		start()
		left, f, err = blockdot.PackFork(a, m, k, order, cost)
		end()
		if f.Slot >= 0 {
			slot, center = uint32(f.Slot+1), uint32(f.Center)
		}
	}
	if err != nil || 4*(left.WorkLen()+1) > wire.MaxWork {
		return false
	}
	put(uint32(left.Bytes()))
	put(uint32(4 * left.WorkLen()))
	put(uint32(left.Records()))
	put(slot)
	put(center)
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
	return sharedMasks()
}

// Each 16-bit support occurs once. Each of the eight fixed pairs is
// touched by 3/4 of the rows, independent of the permutation of columns.
func sharedMasks() bool {
	const m, k = 1 << 16, 16
	a := region[int8](workAddr+1<<20, m*k)
	x := region[int8](workAddr+1<<19, k)
	dst := region[int32](outputAddr, m)
	clear(a)
	for i := range m {
		for j := range k {
			if i&(1<<j) != 0 {
				a[i*k+j] = int8(1 << (j & 7))
			}
		}
	}
	reset()
	q, err := blockdot.PackShared(a, m, k, colpair.Adjacent)
	if err != nil || q.Records() != 8*3*m/4 {
		return false
	}
	buf := region[uint32](workAddr, q.WorkLen())
	// Recover each half independently, so no different pair of support
	// masks can produce the same pair of expected dot products.
	for half := range 2 {
		clear(x)
		for j := range 8 {
			x[half*8+j] = 1
		}
		if q.Right(x, buf) != nil || q.Mul(dst, buf) != nil {
			return false
		}
		for i, v := range dst {
			if v != int32(int8(i>>(8*half))) {
				return false
			}
		}
	}
	return true
}
