package rowspan

// CoverWidth is the largest number of cells in one table segment.
// One cell contains four coefficients (two of the usual pair slots).
const CoverWidth = ChainWidth / 2

// Cover accounts for every occupied cell with disjoint intervals.
// Range endpoints are in cells. A block contains exactly four cells.
type Cover struct {
	Ranges       []Run
	Blocks, Cost int
}

type coverNode struct {
	start, end, previous uint16
}

// CoverSolver is ready for use at its zero value. At most half the
// cells can start distinct occupied runs. The final cover has at most
// one interval per block. Both arrays are reused across row segments.
type CoverSolver struct {
	trace [CoverWidth / 2]coverNode
	out   [CoverWidth / 4]Run
}

type coverPoint struct {
	value, ranges, previous int
}

func (p coverPoint) beats(other coverPoint) bool {
	return p.value < other.value || p.value == other.value && p.ranges < other.ranges
}

// Select returns a minimum-cost cover of the set bits in mask. Prices
// are positive. Ties favor fewer intervals. Padding to a multiple of four
// cells is allowed. The intervals are valid until the next call to Select.
// See docs/BLOCK_COVER.md for the four-state recurrence.
func (s *CoverSolver) Select(width int, mask []uint32, blockPrice, rangePrice uint16) (Cover, error) {
	if s == nil || width < 1 || width > CoverWidth || blockPrice == 0 || rangePrice == 0 ||
		len(mask) != (width+31)/32 || width&31 != 0 && mask[len(mask)-1]>>uint(width&31) != 0 {
		return Cover{}, ErrInput
	}
	a, b := int(blockPrice), int(rangePrice)
	var phase [4]coverPoint
	for j := range phase {
		phase[j].value = unreachable
	}
	var best coverPoint
	n := 0
	for start := nextChange(mask, 0, width, 0); start < width; {
		end := nextChange(mask, start, width, ^uint32(0))
		u := start & 3
		open := coverPoint{best.value - a*(start/4), best.ranges + 1, n}
		if open.beats(phase[u]) {
			phase[u] = open
		}

		// 'end' is exclusive. The last occupied cell is end-1.
		d := (end - 1) / 4
		base := a*d + b
		best.value = unreachable
		for i, t := range phase {
			t.value += base
			if i <= (end-1)&3 {
				t.value += a
			}
			if t.beats(best) {
				best = t
			}
		}
		s.trace[n] = coverNode{uint16(start), uint16(end), uint16(best.previous)}
		n++
		start = nextChange(mask, end, width, 0)
	}
	result := Cover{Cost: best.value, Ranges: s.out[:best.ranges:best.ranges]}
	limit := (width + 3) &^ 3
	for j := best.ranges - 1; j >= 0; j-- {
		end := int(s.trace[n-1].end)
		n = int(s.trace[n-1].previous)
		start := int(s.trace[n].start)
		length := (end - start + 3) &^ 3
		start = min(start, limit-length)
		result.Ranges[j] = Run{start, start + length}
		result.Blocks += length / 4
	}
	return result, nil
}
