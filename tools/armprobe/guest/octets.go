//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

const rightStudy = 4096
const countdownStudy = 8192
const entryStudy = 16384
const directStudy = 32768

// The timing excludes geometry checks and the stream checksum.
// There is no extra transformed matrix in the right setup.
func octetProduct(a, b []int8, want []int32, m, k int, reverse bool, flags uint32) bool {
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
		if flags == directStudy {
			mode = [...]int{blockdot.JumpWords, blockdot.DirectAll, blockdot.DirectLocal, blockdot.DirectBudget}[mode]
		} else if flags == entryStudy {
			mode = [...]int{blockdot.Words8, blockdot.Walk8, blockdot.JumpWords, blockdot.JumpWalk}[mode]
		} else if flags == countdownStudy {
			mode = [...]int{blockdot.Words8, blockdot.Paired8, blockdot.Raw8, blockdot.Walk8}[mode]
		} else if flags == rightStudy {
			mode = [...]int{blockdot.Words8, blockdot.Base8, blockdot.Paired8, blockdot.RightPaired8}[mode]
		} else if flags == 2048 {
			mode = [...]int{blockdot.Index12, blockdot.FrameEight, blockdot.Split12, blockdot.Base8}[mode]
		} else if flags == 1024 {
			mode = [...]int{blockdot.Words8, blockdot.Index12, blockdot.FrameFour, blockdot.FrameEight}[mode]
		}
		start()
		var q *blockdot.Octets4
		var err error
		if flags == entryStudy || flags == directStudy {
			q, err = blockdot.PackEntry4(a, m, k, mode)
		} else {
			q, err = blockdot.PackOctets4(a, m, k, mode)
		}
		end()
		if err != nil {
			return false
		}
		d, h, mixed, extra := q.Ranges()
		put(uint32(q.Bytes()))
		put(uint32(q.Records()))
		put(uint32(d))
		put(uint32(h))
		put(uint32(mixed))
		put(uint32(extra))
		put(uint32(q.Groups()))
		put(uint32(words * 4))
		put(allocated())
		put(q.Checksum())
		if flags == 2048 || flags == rightStudy || flags == countdownStudy || flags == entryStudy || flags == directStudy {
			s, h, r, u := q.OctetCounts()
			put(uint32(s))
			put(uint32(h))
			put(uint32(r))
			put(uint32(u))
			if flags == entryStudy || flags == directStudy {
				for _, n := range q.EntryCounts() {
					put(uint32(n))
				}
			} else if flags == countdownStudy {
				put(uint32(q.FourRemainders()))
			}
		} else if flags == 1024 {
			s, f, r, h := q.FrameCounts()
			put(uint32(s))
			put(uint32(f))
			put(uint32(r))
			put(uint32(h))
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
