package blockdot

// WorkLen gives the number of words for one fresh right vector.
func (a *Matrix) WorkLen() int {
	if a.dm == 0 {
		return a.blocks * 32
	}
	return a.blocks * 33
}

// Right writes consecutive pairs of signed halfwords. For a compressed
// left operand it also records the sum per block to price the origin.
// Padding is always zero on the right even when the left origin is not.
func (a *Matrix) Right(x []int8, buf []uint32) error {
	if a == nil || a.blocks == 0 || len(x) != a.k || len(buf) < a.WorkLen() {
		return ErrShape
	}
	pairsAndSums(x, buf, a.blocks, a.dm != 0)
	return nil
}

func pairsAndSums(x []int8, buf []uint32, blocks int, sums bool) {
	pairs := buf[:32*blocks]
	for b := 0; b < blocks; b++ {
		block := pairs[b*32 : (b+1)*32]
		n := min(Width, len(x))
		vals := x[:n]
		if n < Width {
			clear(block[n/2:])
		}
		var sum int32
		for i := range n / 2 {
			lo, hi := int32(vals[2*i]), int32(vals[2*i+1])
			block[i] = uint32(uint16(lo)) | uint32(hi)<<16
			sum += lo + hi
		}
		if n&1 != 0 {
			block[n/2] = uint32(uint16(int16(vals[n-1])))
			sum += int32(vals[n-1])
		}
		if sums {
			buf[32*blocks+b] = uint32(sum)
		}
		x = x[n:]
	}
}

// Mul overwrites dst using the right operand prepared by Right.
// Skip tests the flag once per block after charging its origin term.
// Both paths read identical compressed data and use the same strides.
func (a *Matrix) Mul(dst []int32, buf []uint32, skip bool) error {
	if a == nil || a.blocks == 0 || len(dst) != a.m || len(buf) < a.WorkLen() || a.dm == 0 && skip {
		return ErrShape
	}
	product(a, dst, buf, skip)
	return nil
}

// The scalar version also serves as a specification of the ARM kernel.
func portable(a *Matrix, dst []int32, buf []uint32, skip bool) {
	at, meta := a.x, a.meta
	for i := range dst {
		var acc int32
		for b := range a.blocks {
			compressed := a.dm != 0
			doTerms := true
			if compressed {
				tag := a.data[meta]
				acc += int32(int16(tag)) * int32(buf[32*a.blocks+b])
				doTerms = !skip || tag&active != 0
			}
			if doTerms {
				for j, pair := range buf[b*32 : b*32+32] {
					var lo, hi int32
					if compressed {
						u := a.data[at+j/4] >> uint((j&3)*4)
						lo, hi = int32(u&15), int32(u>>16&15)
					} else {
						u := a.data[at+j/2] >> uint((j&1)*8)
						lo, hi = int32(int8(u)), int32(int8(u>>16))
					}
					acc += lo*int32(int16(pair)) + hi*int32(int16(pair>>16))
				}
			}
			at += a.dx
			meta += a.dm
		}
		dst[i] = acc
	}
}
