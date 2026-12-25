//go:build chainbench || armprobe

package blockdot

import "math/bits"

// Two unsigned halfwords per word, with a bias of 128. No carries even
// for the full 256 positions. The order is (0,2) in x and (1,3) in y.
func palUnbias(x, y uint32, count int) [4]int32 {
	bias := int32(count) * 128
	return [4]int32{int32(uint16(x)) - bias, int32(uint16(y)) - bias,
		int32(x>>16) - bias, int32(y>>16) - bias}
}

func palPrepare(b []int8, w []uint32, flags byte) [4]int32 {
	if flags == 0 {
		return [4]int32{}
	}
	var x, y uint32
	for i := 0; i < len(b); i += 4 {
		u := uint32(uint8(b[i])^128) | uint32(uint8(b[i+2])^128)<<16
		v := uint32(uint8(b[i+1])^128) | uint32(uint8(b[i+3])^128)<<16
		if flags&palTable != 0 {
			w[i/2], w[i/2+1] = u, v
		}
		x += u
		y += v
	}
	return palUnbias(x, y, len(b)/4)
}

func palScale(out *[4]int32, z [4]int32, d int32) {
	switch d {
	case 1:
		out[0] += z[0]
		out[1] += z[1]
		out[2] += z[2]
		out[3] += z[3]
	case -1:
		out[0] -= z[0]
		out[1] -= z[1]
		out[2] -= z[2]
		out[3] -= z[3]
	case 2:
		out[0] += z[0] << 1
		out[1] += z[1] << 1
		out[2] += z[2] << 1
		out[3] += z[3] << 1
	case -2:
		out[0] -= z[0] << 1
		out[1] -= z[1] << 1
		out[2] -= z[2] << 1
		out[3] -= z[3] << 1
	default:
		out[0] += z[0] * d
		out[1] += z[1] * d
		out[2] += z[2] * d
		out[3] += z[3] * d
	}
}

func palGroup(out *[4]int32, data []byte, w []uint32, b []int8, width, n int, d int32) []byte {
	if len(w) == 0 {
		return palDirectGroup(out, data, b, width, n, d)
	}
	var x, y uint32
	if n < width {
		for _, j := range data[:n] {
			i := 2 * int(j)
			x += w[i]
			y += w[i+1]
		}
		data = data[n:]
	} else {
		for base, v := range data[:width] {
			for ; v != 0; v &= v - 1 {
				i := 2 * (8*base + bits.TrailingZeros8(v))
				x += w[i]
				y += w[i+1]
			}
		}
		data = data[width:]
	}
	palScale(out, palUnbias(x, y, n), d)
	return data
}

func palMAC(out *[4]int32, b []int8, v int32) {
	_ = b[3]
	out[0] += v * int32(b[0])
	out[1] += v * int32(b[1])
	out[2] += v * int32(b[2])
	out[3] += v * int32(b[3])
}

// Mul4 multiplies by an exact signed k-by-4 panel. Both operands and
// the m-by-4 output are row-major. The caller supplies private scratch.
// No intermediate dense matrix or right-side subset sums are needed.
func (p *Palette4) Mul4(dst []int32, b []int8, w []uint32) error {
	return p.multiply(dst, b, w, false)
}

func (p *Palette4) multiply(dst []int32, b []int8, w []uint32, direct bool) error {
	if p == nil || p.k == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || (!direct && len(w) < p.words) {
		return ErrShape
	}
	clear(dst)
	if len(p.raw) > 0 {
		for row := range p.m {
			var v [4]int32
			for j, d := range p.raw[row*p.k:][:p.k] {
				palMAC(&v, b[4*j:], int32(d))
			}
			copy(dst[4*row:4*row+4], v[:])
		}
		return nil
	}
	code, data := p.code, p.data
	for h, flags := range p.flags {
		base := h * paletteSection
		n := min(paletteSection, p.k-base)
		width := (n + 7) / 8
		panel := b[4*base : 4*(base+n)]
		if direct {
			flags &= palTotal
		}
		all := palPrepare(panel, w, flags)
		for i := 0; i < p.m; {
			tag := code[0]
			code = code[1:]
			g, lo := int(tag>>8), int(uint8(tag))
			if g == palSkip {
				i += lo + 1
				continue
			}
			out := (*[4]int32)(dst[4*i:])
			switch g {
			case palList:
				for j := 0; j < 2*(lo+1); j += 2 {
					palMAC(out, panel[4*int(data[j]):], int32(int8(data[j+1])))
				}
				data = data[2*(lo+1):]
			case palRaw:
				for j, x := range data[:n] {
					palMAC(out, panel[4*j:], int32(int8(x)))
				}
				data = data[n:]
			default:
				if g >= palUnit {
					unit := palPairs[g-palUnit]
					pivot := int32(unit[0])
					if pivot != 0 {
						palScale(out, all, pivot)
					}
					data = palGroup(out, data, w, panel, width, lo, int32(unit[1])-pivot)
				} else {
					pivot := int32(int8(lo))
					if pivot != 0 {
						palScale(out, all, pivot)
					}
					for _, v := range code[:g] {
						value := int32(int8(v >> 8))
						data = palGroup(out, data, w, panel, width, int(byte(v)), value-pivot)
					}
					code = code[g:]
				}
			}
			i++
		}
	}
	return nil
}
