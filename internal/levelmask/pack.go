// Package levelmask packs a strided two-level vector, using its
// first value as the base. All callers provide checked dimensions.
package levelmask

import "math/bits"

// Pack writes ceil(k/32) words. A set bit denotes other. Ones counts
// those bits. Runs counts circular entries into the set when requested.
// The final partial word is zero padded and every word is overwritten.
func Pack(src []int32, k, stride int, work []uint32, transitions bool) (first, other int32, u, runs int, ok bool) {
	first = src[0]
	i := 1

	for i < k {
		other = src[i*stride]
		if other != first {
			break
		}
		i++
	}
	if i == k {
		clear(work[:(k-1)/32+1])
		return first, first, 0, 0, true
	}
	seed := uint32(1) << uint(i&31)
	clear(work[:i/32])
	var bad, carry uint32

	for i < k {
		at := i / 32
		rem := min(k-i, 32-i%32)
		mask := seed
		stop := i + rem
		if seed != 0 {
			i++
			seed = 0
		}
		for ; i < stop; i++ {
			v := src[i*stride]
			if v != first {
				mask |= 1 << uint(i&31)
				bad |= uint32(v ^ other)
			}
		}
		if bad != 0 {
			return 0, 0, 0, 0, false
		}
		work[at] = mask
		u += bits.OnesCount32(mask)
		// The first bit is zero, so a circular transition into
		// the first element cannot add a run of ones.
		if transitions {
			runs += bits.OnesCount32(mask &^ (mask<<1 | carry))
			carry = mask >> 31
		}
	}
	return first, other, u, runs, true
}
