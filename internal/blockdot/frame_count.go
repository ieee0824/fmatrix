//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"

	"fmatrix/rowspan"
)

// Count the quartets of the sorted positions without materializing any
// records. Mask positions in a dense run are never part of the stream.
// A quartet may contain positions from both sides of a dense run.
func countFrameGroups(mask *slotMask, ranges []rowspan.Run, width int) int {
	var last [4]int
	index, probe, base, budget, saved := 0, 0, 0, 0, 0
	from := 0
	for part := 0; part <= len(ranges); part++ {
		to := width
		if part < len(ranges) {
			to = ranges[part].Start
		}
		for first := from &^ 31; first < to; first += 32 {
			x := mask[first>>5]
			if first < from {
				x &= ^uint32(0) << uint(from-first)
			}
			if first+32 > to {
				x &= (uint32(1) << uint(to-first)) - 1
			}
			for ; x != 0; x &= x - 1 {
				pos := first + bits.TrailingZeros32(x)
				last[index&3] = pos
				if budget == 0 {
					// First leader, or 15 complete quartets just consumed.
					base, budget, probe = pos, 15, index+4
				} else if index == probe {
					if pos-base <= 255 {
						saved++
						budget--
						probe += 4
					} else {
						// The rejected quartet starts with the next
						// leader. Three following positions are already
						// in the history, so probe again one record later.
						base, budget, probe = last[(index+1)&3], 15, index+1
					}
				}
				index++
			}
		}
		if part < len(ranges) {
			from = ranges[part].End
		}
	}
	return saved
}

// Static dispatch keeps the mask and the range solver on the stack.
func (s *sparseEncoding) measure(mask *slotMask, ranges []rowspan.Run, width, n int) (uint32, int, int) {
	switch s.mode {
	case DirectAll, DirectLocal, DirectBudget:
		return s.directLength(mask, ranges, width, n)
	case Raw8, Walk8:
		tag, _, c := splitLength(mask, ranges, width, n)
		return tag, 2 * c, c
	case Split12:
		return splitLength(mask, ranges, width, n)
	case Right8, RightPaired8:
		return rightLength(mask, ranges, width, n)
	case Base8, Paired8:
		return baseLength(mask, ranges, width, n)
	}
	g := 0
	if n >= 5 {
		g = countFrameGroups(mask, ranges, width)
	}
	return uint32(n), g, g
}
