//go:build armprobe || chainbench

package blockdot

import "fmatrix/rowspan"

const (
	DirectAll    = JumpWalk + 1
	DirectLocal  = DirectAll + 1
	DirectBudget = DirectLocal + 1

	// Verified against the final A32 binary before the QEMU run.
	directStart = 79
)

// The first jump reads byte 0. Zero selects the prefix. If a second
// jump is needed, negating the residual leaves its target in byte 1.
// In both cases the remaining loop count lives above the low 16 bits.
func directCode(c, n int) uint32 {
	if c < 0 || n < 0 || 8*c+n > sliceSlots {
		panic("blockdot: invalid direct section")
	}
	if c+n == 0 {
		return 0
	}
	q := (n + 7) / 8
	skip := 9 * (8*q - n)
	if c == 0 {
		return uint32((q-1)<<16 | (directStart + skip))
	}
	if n > 116 {
		panic("blockdot: invalid bounded suffix")
	}
	z := 0
	if n != 0 {
		z = (q-1)<<8 | (1 + skip)
	}
	return uint32((4096*c - z) << 8)
}

func directSplit(tag int) int {
	if tag == 0 {
		return 0
	}
	if tag&255 != 0 {
		return 8*(1+(tag>>16)) - ((tag&255)-directStart)/9
	}
	c := 1 + ((tag - 1) >> 20)
	z := c*4096 - (tag >> 8)
	if z == 0 {
		return c << 16
	}
	n := 8*(1+(z>>8)) - ((z&255)-1)/9
	return c<<16 | n
}

// Cost in A32 guest instructions relative to JumpWords, for the same
// set of positions. Nonempty sections with no prefix have no surcharge.
func directDelta(c, n int) int {
	if c == 0 {
		return 0
	}
	if n == 0 {
		return 2 - 2*c
	}
	return 5 - 2*c
}

// Give the free groups to all three plans. In a budgeted plan defer
// the only two classes with a positive cost until the matrix is sized.
func (s *sparseEncoding) survey(c, n int) int {
	if s.mode == DirectAll {
		return c
	}
	cost := directDelta(c, n)
	if cost <= 0 {
		if s.mode == DirectBudget {
			s.credit -= cost
		}
		return c
	}
	if s.mode == DirectBudget {
		s.quota[c-1]++
	}
	return 0
}

func (s *sparseEncoding) directLength(mask *slotMask, ranges []rowspan.Run, width, n int) (uint32, int, int) {
	tag, _, c := rightLength(mask, ranges, width, n)
	h := s.survey(c, n-8*c)
	return tag, 2 * h, h
}

func (s *sparseEncoding) finish() {
	if s.mode == DirectBudget {
		s.quota[1] = min(s.quota[1], s.credit)
		s.quota[0] = min(s.quota[0], (s.credit-s.quota[1])/3)
		h := 2*s.quota[1] + s.quota[0]
		s.groups += h
		s.saved += 2 * h
	}
}

// Ties are resolved by matrix order. The scratch bit and the old
// normalized split exist only while emitting the new stream.
func (s *sparseEncoding) choose(split uint32) uint32 {
	c, n := int(split>>16), int(split&65535&^rearrange)
	if s.mode != DirectAll && directDelta(c, n) > 0 {
		if s.quota[c-1] == 0 {
			return uint32(8*c + n)
		}
		s.quota[c-1]--
	}
	return split
}
