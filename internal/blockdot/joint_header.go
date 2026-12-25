//go:build armprobe || chainbench

package blockdot

// A least-cost record costs at most 65545 bytes before its header. The
// high bit announces a nonempty list of windows. Each window has its own
// last bit, so its count need not be stored in this word.
const (
	jointWindows = 1 << 31
	jointLarge   = 0x60000000
	jointEmax    = 65545 / 3
)

// c identical coefficients and e individually stored values. c > 256
// is signalled by the top two bits of the 31-bit payload. Its value is
// stored in the first two column words (jointFold), at no extra cost.
func jointCode(c, e int, v int8, spans bool) uint32 {
	var h uint32
	if spans {
		h = jointWindows
	}
	if c == 0 {
		return h | uint32(e)<<16
	}
	if c <= 256 {
		return h | uint32(e)<<16 | uint32(c-1)<<8 | uint32(uint8(v))
	}
	x := c - 257
	if x >= 16384 {
		// 2*c + 3*e <= 65545 then implies e <= 10754.
		x, e = 32767-x, 32767-e
	}
	return h | jointLarge | uint32(x)<<15 | uint32(e)
}

func jointParse(h uint32) (c, e int, v int8) {
	h &^= jointWindows
	if h < jointLarge {
		if v = int8(h); v != 0 {
			c = 1 + int(uint8(h>>8))
		}
		return c, int(h >> 16), v
	}
	c, e = int(h>>15&16383), int(h&32767)
	if e > jointEmax {
		c, e = 32767-c, 32767-e
	}
	return c + 257, e, 0
}

// At least one of the first 256 gaps in sorted, distinct uint16 values
// fits in a byte: otherwise the endpoints would be >= 65536 apart.
func jointFold(col []uint16, v int8) {
	x := col[:257]
	for i, a := range x[:256] {
		if d := x[i+1] - a; d <= 255 {
			copy(x[2:i+2], x[:i])
			x[0], x[1] = a, d|uint16(uint8(v))<<8
			return
		}
	}
	panic("blockdot: missing short gap")
}

func jointUnfold(a, b uint16) (uint16, uint16, int8) {
	return a, a + (b & 255), int8(b >> 8)
}
