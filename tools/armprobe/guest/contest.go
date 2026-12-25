//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/method4"
	"fmatrix/tools/armprobe/wire"
)

const contestStudy = 262144

// Time preparation and a complete fresh-right product for all families.
// Walks and edits may read already written entries in the destination.
func contestProduct(a, b []int8, want []int32, m, k int, reverse bool) bool {
	if k%4 != 0 {
		return false
	}
	dst := region[int32](outputAddr, len(want)+1)
	for i := range method4.GuestCount {
		id := i
		if reverse {
			id = method4.GuestCount - 1 - i
		}
		reset()
		put(uint32(id))
		start()
		p, err := method4.Prepare(id, a, m, k)
		end()
		if err != nil {
			return false
		}
		size, words := p.Bytes(), p.WorkLen4()
		if size < 0 || words < 0 || words >= wire.MaxWork/4 {
			return false
		}
		used := allocated()
		for _, x := range [...]int{size, 4 * words, int(used)} {
			put(uint32(x))
		}
		w := region[uint32](workAddr, words+1)
		for j := range w {
			w[j] = 0x761ede33
		}
		for j, v := range want {
			dst[j] = ^v
		}
		dst[len(want)] = 0x2e67ab13
		start()
		err = p.Mul4(dst[:len(want):len(want)], b, w[:words:words])
		end()
		if err != nil || allocated() != used || w[words] != 0x761ede33 || dst[len(want)] != 0x2e67ab13 {
			return false
		}
		for j, v := range want {
			if dst[j] != v {
				put(uint32(j + 1))
				put(uint32(dst[j]))
				put(uint32(v))
				return false
			}
		}
		put(0)
	}
	return true
}
