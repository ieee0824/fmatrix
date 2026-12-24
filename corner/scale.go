package corner

import "math/bits"

// scalePrefix divides every state by the largest common power of two
// of its owner's levels. Moments are integer linear combinations of
// level changes, including a possible virtual close with weight zero.
// On success all entries of shifts are in [0,62].
func scalePrefix(events []change, owners int) []uint8 {
	shifts := make([]uint8, owners)
	for i := range shifts {
		shifts[i] = 64
	}
	for i := range events {
		e := &events[i]
		shifts[e.owner] = min(shifts[e.owner], uint8(bits.TrailingZeros64(uint64(e.value))))
	}
	var used bool
	for i, v := range shifts {
		if v == 64 {
			shifts[i] = 0
		} else if v > 0 {
			used = true
		}
	}
	if !used {
		return nil
	}
	for i := range events {
		e := &events[i]
		s := shifts[e.owner]
		e.value >>= s
		e.moment >>= s
	}
	return shifts
}

// For some state (v0,h0) the normalized level v0 is odd. Thus a common
// shear h -> h-lambda*v divisible by 2^d must satisfy lambda=h0/v0
// modulo 2^d. Five Newton steps from 1 suffice for the low 32 bits.
// The last close is essential: two odd changes of this owner are at
// distinct times and their separation is a multiple of 2^d, so d<=30.
func commonShear(events []change) (residue uint32, d uint8) {
	if len(events) == 0 {
		return 0, 0
	}
	for i := range events {
		e := &events[i]
		if e.value&1 == 0 {
			continue
		}
		inverse := uint32(1)
		for range 5 {
			inverse *= 2 - uint32(e.value)*inverse
		}
		residue = inverse * uint32(e.moment)
		break
	}
	d = 30
	for i := range events {
		e := &events[i]
		x := uint32(e.moment) - residue*uint32(e.value)
		d = min(d, uint8(bits.TrailingZeros32(x)))
		if d == 0 {
			break
		}
	}
	return residue & ((1 << d) - 1), d
}

// signedHalf returns a common lambda in [0,k] of the required residue
// class making v and (h-lambda*v)/2^d fit signed 16-bit words.
// When split is true, states with v=0 can use all 32 bits for h.
// Only the folded states have to fit. The bound on h is checked before
// adding a rounding term or negating h, including for negative levels.
func signedHalf(events []change, k int, residue uint32, d uint8, split bool) (int64, bool) {
	lo, hi := int64(0), int64(k)
	minH, maxH := int64(-32768)<<d, int64(32767)<<d
	for i := range events {
		e := &events[i]
		v, h := e.value, e.moment
		if v < -32768 || v > 32767 {
			return 0, false
		}
		if v == 0 {
			if !split && (h < minH || h > maxH) {
				return 0, false
			}
			continue
		}
		minimum, maximum := minH, maxH
		// If any lambda fits, h is in this conservative, overflow-safe range.
		limit := int64(k)*32768 - minH
		if h < -limit || h > limit {
			return 0, false
		}
		if v < 0 {
			v, h, minimum, maximum = -v, -h, -maxH, -minH
		}
		// Avoid division when the current endpoint already fits.
		if h-lo*v > maximum {
			lo = (h - maximum + v - 1) / v
		}
		if h-hi*v < minimum {
			if h < minimum {
				return 0, false
			}
			hi = (h - minimum) / v
		}
		if lo > hi {
			return 0, false
		}
	}
	c := lo + ((int64(residue) - lo) & ((1 << d) - 1))
	return c, c <= hi
}

// The low 32 quotient bits are exact even if the subtraction wraps.
// d<=30 leaves at least 34 low bits after division by 2^d.
func quotient(h, v, c int64, d uint8) uint32 {
	return uint32((uint64(h) - uint64(v)*uint64(c)) >> d)
}
