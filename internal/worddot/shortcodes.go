package worddot

import "math/bits"

// For four one- or two-bit digits there are at most 256 patterns.
// Cache the local recipe while packing the left operand, then throw
// the table away. Each reference occupies one byte (coefficient and
// four positions); the high byte holds the two mass counts.
func shortCodes(w int, minimize bool) [256]uint32 {
	var codes [256]uint32
	for index := 1; index < 1<<(4*w); index++ {
		var row [4]int8
		for j := range row {
			row[j] = int8(index>>(w*j)) << (8 - w) >> (8 - w)
		}
		mass, pos, set := quadStats(quad(row[:]))
		var items [3]uint16
		if minimize {
			emitBasis(items[:], row[:], 0, catalog(nil).recipe(set))
		} else {
			emitDistinct(items[:], row[:], 0, set)
		}
		code := uint32(mass)<<24 | uint32(pos)<<28
		for i, v := range items {
			code |= uint32(v>>8&0xf0|v&15) << (8 * i)
		}
		codes[index] = code
	}
	return codes
}

// The product gathers four two-bit digits: the coefficients are
// 1, 4, 16 and 64. The sum cannot exceed 255.
func shortIndex(z uint32, w int) byte {
	if w == 1 {
		return gather(z) & 15
	}
	return byte((z & 0x03030303) * 0x01041040 >> 24)
}

func (s *Masks) scanShort(a []int8, codes *[256]uint32, fill bool) (int, int, error) {
	invalid := uint32(256-(1<<s.w)) * 0x01010101
	var at, parts, index int
	for start := 0; start < s.k; start += s.span {
		end := min(start+s.span, s.k)
		for i := range s.m {
			row := a[i*s.k+start : i*s.k+end]
			var cut chunk
			for pos := 0; pos < len(row); pos += 4 {
				var z uint32
				if pos+4 <= len(row) {
					z = quad(row[pos : pos+4])
				} else {
					for j, v := range row[pos:] {
						z |= uint32(byte(v)) << (8 * j)
					}
				}
				if z == 0 {
					continue
				}
				if !fill && (z^z<<1)&invalid != 0 {
					return 0, 0, ErrValue
				}
				code := codes[shortIndex(z, s.w)]
				mass := int(code >> 24 & 15)
				if cut.mass+mass > 257 {
					parts = s.closeChunk(cut, parts, fill)
					cut = chunk{}
				}
				cut.mass += mass
				cut.bias += 127*mass + int(code>>28)
				terms := code & 0xffffff
				count := (bits.Len32(terms) + 7) / 8
				if fill {
					for j := 0; terms != 0; j++ {
						s.items[at+j] = uint16(terms&0xf0)<<8 | uint16(pos<<2) | uint16(terms&15)
						terms >>= 8
					}
				}
				at += count
				cut.count += count
			}
			parts = s.closeChunk(cut, parts, fill)
			if fill {
				s.ends[index] = int32(parts)
			}
			index++
		}
	}
	return at, parts, nil
}
