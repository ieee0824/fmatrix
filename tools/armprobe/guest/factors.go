//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

const factorStudy = 65536
const gatherStudy = 131072

// Both layouts run the same octet kernel on either the original left
// operand or its incidence classes. All gathers and sums are timed.
func factorProduct(a, b []int8, want []int32, m, k int, reverse, gather bool) bool {
	if k%4 != 0 {
		return false
	}
	dst := region[int32](outputAddr, len(want)+1)
	methods := 4
	if gather {
		methods = 6
	}
	for i := range methods {
		method := i
		if reverse {
			method = methods - 1 - i
		}
		mode := blockdot.Words8
		if method&1 != 0 {
			mode = blockdot.RightPaired8
		}
		reset()
		put(uint32(method))
		var q *blockdot.Octets4
		var f *blockdot.Factors4
		var err error
		start()
		if method >= 2 {
			f, err = blockdot.PackFactors4(a, m, k, mode)
		} else {
			q, err = blockdot.PackOctets4(a, m, k, mode)
		}
		end()
		if err != nil {
			return false
		}
		var size, records, dense, ranges, mixed, extra, groups, words, sections, h, p, u, d, r, v int
		var checksum uint32
		if method >= 2 {
			size, records, groups, words = f.Bytes(), f.Records(), f.Groups(), f.WorkLen4()
			checksum = f.Checksum()
			sections, h, p, u = f.OctetCounts()
			d, r, v = f.Classes(), f.References(), f.EndWords()
		} else {
			size, records, groups, words = q.Bytes(), q.Records(), q.Groups(), q.WorkLen4()
			checksum = q.Checksum()
			sections, h, p, u = q.OctetCounts()
			dense, ranges, mixed, extra = q.Ranges()
		}
		if words+1 > wire.MaxWork/4 {
			return false
		}
		for _, x := range [...]int{size, records, dense, ranges, mixed, extra, groups, words * 4, int(allocated()), int(checksum), sections, h, p, u, d, r, v} {
			put(uint32(x))
		}
		work := region[uint32](workAddr, words+1)
		for j := range work {
			work[j] = 0x761ede33
		}
		total := allocated()
		for phase := range 2 {
			for j, v := range want {
				dst[j] = ^v
			}
			dst[len(want)] = 0x2e67ab13
			var ok bool
			start()
			if method >= 2 {
				ok = f.RunWithGather(b, work[:words:words], dst[:len(want):len(want)], phase == 0, method >= 4)
			} else {
				ok = q.Run(b, work[:words:words], dst[:len(want):len(want)], phase == 0)
			}
			end()
			if !ok || total != allocated() || work[words] != 0x761ede33 || dst[len(want)] != 0x2e67ab13 {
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
