//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

// Left setup includes storage and the vote, but excludes inspection.
// There is no extra transformed matrix in the right setup.
func cellProduct(a, b []int8, want []int32, m, k int, reverse bool) bool {
	words := 2 * ((k + 15) &^ 15)
	if k%4 != 0 || 4*(words+1) > wire.MaxWork {
		return false
	}
	dst := region[int32](outputAddr, len(want)+1)
	work := region[uint32](workAddr, words+1)
	for i := range 4 {
		mode := i
		if reverse {
			mode = 3 - i
		}
		reset()
		put(uint32(mode))
		start()
		q, err := blockdot.PackCellProbe4(a, m, k, mode)
		end()
		if err != nil {
			return false
		}
		tags := q.Codes()
		put(uint32(q.Bytes() + len(tags)))
		put(uint32(q.SparseRecords()))
		put(uint32(q.DensePairs()))
		put(uint32(q.DenseSegments()))
		put(uint32(q.MixedSegments()))
		put(uint32(q.ExtraRanges()))
		put(uint32(q.Groups()))
		put(uint32(words * 4))
		put(allocated())
		put(uint32(len(tags)))
		for off := 0; off < len(tags); off += 16 {
			var word uint32
			for j, v := range tags[off:min(off+16, len(tags))] {
				word |= uint32(v) << (2 * j)
			}
			put(word)
		}
		for i := range work {
			work[i] = 0x761ede33
		}
		total := allocated()
		for phase := range 2 {
			for i, v := range want {
				dst[i] = ^v
			}
			dst[len(want)] = 0x2e67ab13
			start()
			ok := q.Run(b, work[:words:words], dst[:len(want):len(want)], phase == 0)
			end()
			if !ok || allocated() != total || work[words] != 0x761ede33 || dst[len(want)] != 0x2e67ab13 {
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
	}
	return true
}
