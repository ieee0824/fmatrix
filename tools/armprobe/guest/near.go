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

// Cover every possible zero pattern in four consecutive input words.
// Record totals are from the enumeration of arbitrary matchings in
// TestMinimumNearRecords. Test signed weights and every actual output.
func nearDomain() bool {
	const m, k = 1 << 16, 16
	a := region[int8](workAddr+1<<20, m*k)
	x := region[int8](workAddr+1<<19, k)
	dst := region[int32](outputAddr, m)
	want := region[int32](outputAddr+1<<20, m)
	clear(a)
	clear(want)
	for j := range x {
		x[j] = int8(19*j + 53)
	}
	for i := range m {
		for j, v := range x {
			if i&(1<<j) == 0 {
				continue
			}
			w := int8((i*29 + j*47) | 1)
			a[i*k+j] = w
			want[i] += int32(w) * int32(v)
		}
	}
	for _, v := range [...]struct{ r, n int }{{1, 356807}, {2, 310293}, {3, 292436}, {4, 284785}, {8, 278784}, {15, 278528}} {
		reset()
		q, err := blockdot.PackNear(a, m, k, v.r)
		if err != nil || q.Records() != v.n {
			return false
		}
		buf := region[uint32](workAddr, q.WorkLen())
		for i := range dst {
			dst[i] = 0x5aa55aa5
		}
		if q.Right(x, buf) != nil || q.Mul(dst, buf) != nil {
			return false
		}
		for i, w := range want {
			if dst[i] != w {
				return false
			}
		}
	}
	return true
}
