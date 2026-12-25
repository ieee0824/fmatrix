//go:build chainbench || armprobe

package blockdot

import "math/bits"

// MulDirect4 uses the very same stream as Mul4 with no caller workspace.
// It expands the four signed bytes only when an index actually uses them.
// A nonzero pivot still needs one full sum of that section of b.
func (p *Palette4) MulDirect4(dst []int32, b []int8) error {
	return p.multiply(dst, b, nil, true)
}

// Use explicit byte order and allow unaligned inputs. This expansion
// is charged once per selected index, unlike palPrepare's shared table.
func palLoad(b []int8) (uint32, uint32) {
	_ = b[3]
	word := uint32(uint8(b[0])) | uint32(uint8(b[1]))<<8 |
		uint32(uint8(b[2]))<<16 | uint32(uint8(b[3]))<<24
	word ^= 0x80808080
	return word & 0x00ff00ff, (word >> 8) & 0x00ff00ff
}

func palDirectGroup(out *[4]int32, data []byte, b []int8, width, n int, d int32) []byte {
	var x, y uint32
	if n < width {
		for _, j := range data[:n] {
			u, v := palLoad(b[4*int(j):])
			x += u
			y += v
		}
		data = data[n:]
	} else {
		for base, mask := range data[:width] {
			for ; mask != 0; mask &= mask - 1 {
				i := 4 * (8*base + bits.TrailingZeros8(mask))
				u, v := palLoad(b[i:])
				x += u
				y += v
			}
		}
		data = data[width:]
	}
	palScale(out, palUnbias(x, y, n), d)
	return data
}
