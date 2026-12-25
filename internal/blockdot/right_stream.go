//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"

	"fmatrix/rowspan"
)

const Right8 = Base8 + 1

// Temporary sizing hint in the low half of a count word. The maximum
// segment holds 4096 records. Emission clears this bit before use.
const rearrange = 1 << 15

func rightLength(mask *slotMask, ranges []rowspan.Run, width, n int) (uint32, int, int) {
	tag, saved, c := baseLength(mask, ranges, width, n)
	if c == 0 || c == n/8 {
		return tag, saved, c
	}
	r := rightScan(mask, ranges, width, nil)
	if r == c {
		return tag, saved, c
	}
	if r < c || r > n/8 {
		panic("blockdot: impossible short group count")
	}
	return uint32(r<<16 | rearrange | (n - 8*r)), n/8 + r, r
}

// When writing, the mask is scratch with the dense runs already cleared.
// No future input bit can be cleared by a match: the selected positions
// are at or to the right of the current slot in this descending scan.
func rightScan(mask *slotMask, ranges []rowspan.Run, width int, dst *rightSink) int {
	var q rightSlots
	var slots [8]uint32
	var picked *[8]uint32
	if dst != nil {
		picked = &slots
	}
	to, groups := width, 0
	for part := len(ranges); part >= 0; part-- {
		from := 0
		if part != 0 {
			from = ranges[part-1].End
		}
		for base := (to - 1) &^ 31; base >= from&^31 && base < to; base -= 32 {
			x := mask[base>>5]
			if base < from {
				x &= ^uint32(0) << uint(from-base)
			}
			if base+32 > to {
				x &= (uint32(1) << uint(to-base)) - 1
			}
			for x != 0 {
				bit := 31 - bits.LeadingZeros32(x)
				x &^= 1 << bit
				if q.take(uint32(base+bit), picked) {
					groups++
					if dst != nil {
						dst.put(mask, &slots)
					}
				}
			}
		}
		if part != 0 {
			to = ranges[part-1].Start
		}
	}
	return groups
}

type rightSink struct {
	row  []int8
	fast []uint32
	mode int
}

func slotRecord(row []int8, u uint32) uint32 {
	j := int(u&^1)*2 + int(u&1)
	x := u<<panelPairShift | uint32(uint8(row[j]))
	if j+2 < len(row) {
		x |= uint32(uint8(row[j+2])) << 8
	}
	return x
}

// Groups arrive in descending anchor order. Write from the end so that
// the product sees increasing anchors even in the rearranged segments.
func (s *rightSink) put(mask *slotMask, group *[8]uint32) {
	var records [8]uint32
	for i, u := range group {
		records[i] = slotRecord(s.row, u)
		mask[u>>5] &^= 1 << (u & 31)
	}
	end := len(s.fast) - 6
	putShort(s.fast[end:], records[:], s.mode)
	s.fast = s.fast[:end]
}

func (buf *frameBuffer) rightMask(row []int8) *slotMask {
	m := (*slotMask)(buf.input[:sliceSlots/32])
	m.fill(row, nil)
	return m
}

func excludeDense(m *slotMask, start, end int) {
	for start < end {
		next := min(end, (start&^31)+32)
		m[start>>5] &^= (uint32(1)<<uint(next-start) - 1) << uint(start&31)
		start = next
	}
}

// The spare input buffer serves as a 4096-bit mask. After selecting
// the groups, its remaining set bits give a sorted absolute stream.
func (buf *frameBuffer) writeRight(row []int8, m *slotMask) {
	w := rightSink{row: row, fast: buf.fast, mode: buf.mode}
	width := naturalSlots(len(row))
	rightScan(m, nil, width, &w)
	if len(w.fast) != 0 {
		panic("blockdot: short prefix size")
	}
	if buf.mode >= DirectAll {
		// Once all anchors are known, difference them from the back.
		for i := len(buf.fast) - 6; i > 0; i -= 6 {
			buf.fast[i] -= buf.fast[i-6] & 0xfff00000
		}
		buf.fast = nil
		for i, b := range m[:(width+31)/32] {
			for ; b != 0; b &= b - 1 {
				buf.out[0] = slotRecord(row, uint32(32*i+bits.TrailingZeros32(b)))
				buf.out = buf.out[1:]
			}
		}
		if len(buf.out) != buf.after {
			panic("blockdot: regrouped suffix size")
		}
		return
	}
	buf.fast = nil
	var spare [8]uint32
	n := 0
	for i, b := range m[:(width+31)/32] {
		for ; b != 0; b &= b - 1 {
			spare[n] = slotRecord(row, uint32(32*i+bits.TrailingZeros32(b)))
			n++
			if n == 8 {
				buf.out = putOctet(buf.out, spare[:], false)
				n = 0
			}
		}
	}
	copy(buf.out[:n], spare[:n])
	buf.out = buf.out[n:]
	if len(buf.out) != buf.after {
		panic("blockdot: absolute remainder size")
	}
}
