//go:build armprobe || chainbench

package blockdot

import (
	"cmp"
	"slices"
)

const (
	partialTransient = 1 << 14
	partialMinus     = 1 << 15
	partialLimit     = partialTransient
)

// The carry of a class says whether its partial sum is in the accumulator
// that survives the current row. When the desired bit and carry differ,
// make a lasting change only if the next desired bit agrees with this one.
// A short hole costs one subtraction instead of a stop and a restart.
// Scan only the ones and their intervening gaps. See docs/PARTIAL_DICT.md.
func partialEvents(rows []uint16, m int, emit func(int, uint16)) int {
	n, active := 0, false
	for i := 0; i < len(rows); {
		start := int(rows[i])
		end := start + 1
		i++
		for i < len(rows) && int(rows[i]) == end {
			i++
			end++
		}
		if !active {
			active = end-start >= 2
			if emit != nil {
				kind := uint16(0)
				if !active {
					kind = partialTransient
				}
				emit(start, kind)
			}
			n++
		}
		if active && end < m {
			next := m
			if i < len(rows) {
				next = int(rows[i])
			}
			active = next-end == 1
			if emit != nil {
				kind := uint16(partialMinus)
				if active {
					kind |= partialTransient
				}
				emit(end, kind)
			}
			n++
		}
	}
	return n
}

// Count one unit per coefficient-pair visit and two per four-int32
// partial read/write. A mixed execution also stores and then reads a
// complete residual result (4*m units). Minimize this proxy before the
// separate exact cap on the retained bytes plus scratch space.
type partialOffer struct{ index, gain int }

func selectPartial(cs []incidenceClass, m, limit int) ([]bool, int) {
	total := 0
	var offers []partialOffer
	for j, c := range cs {
		gain := (len(c.rows)-1)*len(c.slots) - 2*(1+partialEvents(c.rows, m, nil))
		total += gain
		if gain > 0 {
			offers = append(offers, partialOffer{j, gain})
		}
	}
	if len(offers) > limit {
		slices.SortFunc(offers, func(a, b partialOffer) int {
			if d := cmp.Compare(b.gain, a.gain); d != 0 {
				return d
			}
			return cmp.Compare(a.index, b.index)
		})
		offers = offers[:limit]
	}
	gain := -4 * m
	for _, p := range offers {
		gain += p.gain
	}
	if limit >= len(cs) && total > 0 && total >= gain {
		chosen := make([]bool, len(cs))
		for i := range chosen {
			chosen[i] = true
		}
		return chosen, total
	}
	if gain <= 0 {
		return nil, 0
	}
	chosen := make([]bool, len(cs))
	for _, p := range offers {
		chosen[p.index] = true
	}
	return chosen, gain
}
