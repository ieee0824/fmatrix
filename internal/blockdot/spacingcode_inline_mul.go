//go:build armprobe || chainbench

package blockdot

// Expand the transition index into a run of ones. Each displacement
// now depends only on the header, not on the previous displacement.
func inlineSpacingRegular(x []uint32) [8]uint32 {
	h, t := x[0], x[5]
	a := h >> 20
	b := uint32(127) << ((h >> 17) & 7)
	return [8]uint32{
		a,
		a + 1 + (h >> 10 & 127) + (b << 7 & 128),
		a + 2 + (h >> 3 & 127) + (b << 6 & 128),
		a + 3 + ((h&7)<<4 | t&15) + (b << 5 & 128),
		a + 4 + (t >> 4 & 127) + (b << 4 & 128),
		a + 5 + (t >> 11 & 127) + (b << 3 & 128),
		a + 6 + (t >> 18 & 127) + (b << 2 & 128),
		a + 7 + (t >> 25) + (b << 1 & 128),
	}
}

func inlineSpacingLong(x []uint32, tag uint32) [8]uint32 {
	h, t := x[0], x[5]
	a := h >> 20
	b := uint32(127) << (tag >> 27)
	return [8]uint32{
		a,
		a + 1 + (h >> 11 & 511) + (b << 9 & 512),
		a + 2 + (h >> 2 & 511) + (b << 8 & 512),
		a + 3 + (t & 511) + (b << 7 & 512),
		a + 4 + (t >> 9 & 511) + (b << 6 & 512),
		a + 5 + (t >> 18 & 511) + (b << 5 & 512),
		a + 6 + (h&3 | (t>>27)<<2 | (tag>>16&3)<<7) + (b << 4 & 512),
		a + 7 + (tag >> 18 & 511) + (b << 3 & 512),
	}
}

func inlineSpacingCounts(tag uint32) (regular, left uint32, long bool) {
	if tag&127 == 0 {
		return tag >> 16, tag >> 7 & 127, false
	}
	return tag >> 7 & 511, (tag & 127) - 1, true
}

func inlineSpacingSparse(dst *lanes, right, src []uint32, tag uint32) []uint32 {
	regular, left, long := inlineSpacingCounts(tag)
	for range regular {
		spacingShortDot(dst, right, src, inlineSpacingRegular(src))
		src = src[6:]
	}
	if long {
		spacingShortDot(dst, right, src, inlineSpacingLong(src, tag))
		src = src[6:]
	}
	if left == 0 {
		return src
	}
	// Only the original absolute and tail regions remain.
	return spacingSparse(dst, right, src, nil, left)
}

// Mul4 matches the portable Spacing4 control for the dense path and
// the fresh right-hand side. No high-pattern table is required.
func (q *InlineSpacing4) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.p == nil || len(dst) != 4*q.p.m || len(b) != 4*q.p.k || len(w) < q.WorkLen4() {
		return ErrShape
	}
	p := q.p
	if p.stride == 0 {
		clear(dst)
		return nil
	}
	w = w[:q.WorkLen4()]
	for i := range p.k {
		v := b[i*4:][:4]
		w[i] = uint32(uint8(v[0])) | uint32(uint8(v[1]))<<8 | uint32(uint8(v[2]))<<16 | uint32(uint8(v[3]))<<24
	}
	clear(w[p.k:])
	g := len(p.desc) / p.m
	sparse, dense, extra := p.sparse, p.dense, p.outside
	for i := range p.m {
		var y lanes
		for h, d := range p.desc[i*g:][:g] {
			if d == 0 {
				continue
			}
			right := w[2*sliceSlots*h:]
			if d&denseFlag == 0 {
				sparse = inlineSpacingSparse(&y, right, sparse, d)
				continue
			}
			if d&mixedFlag != 0 {
				sparse = inlineSpacingSparse(&y, right, sparse, extra[0])
				extra = extra[1:]
			}
			first := int(d&positionMask) >> 16
			for {
				n := int(uint16(d)) + int(d&1)
				// Row intervals may be padded to 16 bytes on the left.
				// Only columns actually present on the right are read.
				count := min(2*n, len(right)-2*first)
				for j, v := range dense[:count] {
					x := right[2*first+j]
					y[0] += int32(v) * int32(int8(x))
					y[1] += int32(v) * int32(int8(x>>8))
					y[2] += int32(v) * int32(int8(x>>16))
					y[3] += int32(v) * int32(int8(x>>24))
				}
				dense = dense[2*n:]
				if d&1 == 0 {
					break
				}
				d, extra = extra[0], extra[1:]
				first += n + int(d>>panelPairShift)
			}
		}
		y.put(dst, i)
	}
	return nil
}
