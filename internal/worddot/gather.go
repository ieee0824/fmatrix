package worddot

// Concatenating bytes explicitly also handles unaligned slices and
// big-endian hosts without an unsafe cast.
func quad(x []int8) uint32 {
	_ = x[3]
	return uint32(byte(x[0])) | uint32(byte(x[1]))<<8 | uint32(byte(x[2]))<<16 | uint32(byte(x[3]))<<24
}

// Four bytes each contain one bit at offsets 0 and 4. Multiplication
// gathers them in the high byte with coefficients 1,2,4,8. No carry can
// enter that byte: each byte sum is bounded by 17*(1+2+4+8) = 255.
func gather(x uint32) byte { return byte((x & 0x11111111) * 0x01020408 >> 24) }

// A signed digit fits in w bits iff all adjacent bits from w-1
// through 7 agree. Bit zero is masked away, so shifts across a byte
// boundary cannot create a false rejection. Check all eight bytes
// before keeping their low nibbles.
func transpose(dst []byte, src []int8, w int) bool {
	invalid := uint32(256-(1<<w)) * 0x01010101
	for len(src) >= 8 {
		a, b := quad(src[:4]), quad(src[4:8])
		if ((a^a<<1)|(b^b<<1))&invalid != 0 {
			return false
		}
		z := a&0x0f0f0f0f | b<<4&0xf0f0f0f0
		switch w {
		case 4:
			dst[3] = gather(z >> 3)
			dst[2] = gather(z >> 2)
			fallthrough
		case 2:
			dst[1] = gather(z >> 1)
			fallthrough
		case 1:
			dst[0] = gather(z)
		}
		dst = dst[w:]
		src = src[8:]
	}
	if len(src) > 0 {
		bias := 1 << (w - 1)
		for t, x := range src {
			if int(x) < -bias || int(x) >= bias {
				return false
			}
			for b := range w {
				dst[b] |= ((byte(x) >> b) & 1) << t
			}
		}
	}
	return true
}
