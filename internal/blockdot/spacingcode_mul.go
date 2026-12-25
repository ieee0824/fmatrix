//go:build armprobe || chainbench

package blockdot

func spacingRegular(x []uint32) [8]uint32 {
	h, t := x[0], x[5]
	a := h >> 20
	return [8]uint32{a, a + (h >> 14 & 63), a + (h & 127), a + (h >> 7 & 127),
		a + (t & 255), a + (t >> 8 & 255), a + (t >> 16 & 255), a + (t >> 24)}
}

func spacingWide(x, table []uint32) [8]uint32 {
	h, t := x[0], x[5]
	a := h >> 20
	q := table[(h&3)<<8|(t>>24)]
	return [8]uint32{
		a,
		a + 1 + (h >> 14 & 63) + ((q & 15) << 6),
		a + 2 + (h >> 8 & 63) + ((q >> 4 & 15) << 6),
		a + 3 + (h >> 2 & 63) + ((q >> 8 & 15) << 6),
		a + 4 + (t & 63) + ((q >> 12 & 15) << 6),
		a + 5 + (t >> 6 & 63) + ((q >> 16 & 15) << 6),
		a + 6 + (t >> 12 & 63) + ((q >> 20 & 15) << 6),
		a + 7 + (t >> 18 & 63) + ((q >> 24 & 15) << 6),
	}
}

func spacingAbsolute(x []uint32) [8]uint32 {
	a, b, c := x[4], x[5], x[6]
	return [8]uint32{a & 4095, a >> 12 & 4095, a>>24 | (b&15)<<8, b >> 4 & 4095,
		b >> 16 & 4095, b>>28 | (c&255)<<4, c >> 8 & 4095, c >> 20}
}

func spacingAccumulate(dst *lanes, right []uint32, slot, weights uint32) {
	j := 2*slot - (slot & 1)
	a, b := int32(int8(weights)), int32(int8(weights>>8))
	x, y := right[j], right[j+2]
	dst[0] += a*int32(int8(x)) + b*int32(int8(y))
	dst[1] += a*int32(int8(x>>8)) + b*int32(int8(y>>8))
	dst[2] += a*int32(int8(x>>16)) + b*int32(int8(y>>16))
	dst[3] += a*int32(int8(x>>24)) + b*int32(int8(y>>24))
}

func spacingShortDot(dst *lanes, right, x []uint32, slots [8]uint32) {
	for j, u := range slots {
		z := x[1+j/2] >> uint(8*(j&1))
		spacingAccumulate(dst, right, u, z&255|(z>>8)&0xff00)
	}
}

func spacingSparse(dst *lanes, right, src, table []uint32, tag uint32) []uint32 {
	for range tag >> 16 {
		spacingShortDot(dst, right, src, spacingRegular(src))
		src = src[6:]
	}
	for range (tag >> 8) & 255 {
		spacingShortDot(dst, right, src, spacingWide(src, table))
		src = src[6:]
	}
	for range (tag & 255) / 8 {
		for j, u := range spacingAbsolute(src) {
			spacingAccumulate(dst, right, u, src[j/2]>>uint(16*(j&1)))
		}
		src = src[7:]
	}
	for range tag & 7 {
		spacingAccumulate(dst, right, src[0]>>20, src[0])
		src = src[1:]
	}
	return src
}

// Mul4 computes A*B directly into four int32 lanes per row. The same
// portable Go loops and packed right rows are used by all four modes.
// Dense ranges and the scalar tail do not touch the high-pattern table.
func (q *Spacing4) Mul4(dst []int32, b []int8, w []uint32) error {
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
				sparse = spacingSparse(&y, right, sparse, q.high, d)
				continue
			}
			if d&mixedFlag != 0 {
				sparse = spacingSparse(&y, right, sparse, q.high, extra[0])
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
