package factorgrid

import "math/bits"

// At every step the mask contains exactly d set bits, padding the
// left with already consumed and the right with untouched fake rows.
type windowStep struct {
	next int32
	move int8
}
type windowStates struct {
	d, count int
	masks    []uint32
	edges    []windowStep
	offset   []int
}

func windowCount(d int) int {
	x := uint64(1)
	for i := 1; i <= d; i++ {
		x = x * uint64(d+i) / uint64(i)
	}
	return int(x)
}

func makeWindowStates(d, count int) windowStates {
	s := windowStates{d: d, count: count, masks: make([]uint32, 0, count), offset: make([]int, count+1)}
	index := make([]int32, 1<<(2*d))
	// Enumerate words of fixed population. The first one corresponds
	// to the unchanged prefix for any boundary, including both ends.
	for mask := uint32((1 << d) - 1); int(mask) < len(index); {
		index[mask] = int32(len(s.masks))
		s.masks = append(s.masks, mask)
		low := mask & -mask
		high := mask + low
		mask = high | (((mask ^ high) >> 2) / low)
	}
	for j, b := range s.masks {
		s.offset[j] = len(s.edges)
		available := uint32(1<<(2*d+1)-1) &^ b
		// If the oldest row is pending it reaches its deadline now.
		if b&1 == 0 {
			available = 1
		}
		for available != 0 {
			k := bits.TrailingZeros32(available)
			next := index[(b|1<<k)>>1]
			s.edges = append(s.edges, windowStep{next, int8(k - d)})
			available &= available - 1
		}
	}
	s.offset[count] = len(s.edges)
	return s
}

func (s *windowStates) steps(j int) []windowStep {
	return s.edges[s.offset[j]:s.offset[j+1]]
}

func (s *windowStates) priceTable(m int, e *windowEvents) []int32 {
	p := make([]int32, (m+1)*s.count)
	var scratch []int32
	for k := 0; k <= m; k++ {
		var hist []int32
		if e.transform(k, s.d, s.count) {
			if scratch == nil {
				scratch = make([]int32, 1<<(2*s.d))
			}
			hist = scratch
		}
		e.price(k, s.d, s.masks, p[k*s.count:(k+1)*s.count], hist)
	}
	return p
}

// Optimize peak in one pass. Minimizing (peak,area) lexicographically
// on each prefix is unsafe: a larger peak later can erase a difference
// between the two earlier peaks while preserving the difference in area.
func (s *windowStates) minimum(m int, prices []int32) int32 {
	a, b := make([]int32, s.count), make([]int32, s.count)
	inf := int32(linearMax + 1)
	for j := 1; j < s.count; j++ {
		a[j] = inf
	}
	for k := m - 1; k >= 0; k-- {
		for j := range b {
			least := inf
			for _, edge := range s.steps(j) {
				t := k + int(edge.move)
				if t >= 0 && t < m {
					least = min(least, a[edge.next])
				}
			}
			b[j] = max(least, prices[k*s.count+j])
		}
		a, b = b, a
	}
	return a[0]
}

type windowDistance struct{ area, travel uint64 }

// With the optimal peak fixed, minimize integrated liveness, then
// total displacement. Replace dead prices in place with edge choices.
func (s *windowStates) plan(m int, prices []int32, peak int32) ([]int, windowDistance) {
	inf := windowDistance{^uint64(0), 0}
	a, b := make([]windowDistance, s.count), make([]windowDistance, s.count)
	for j := 1; j < s.count; j++ {
		a[j] = inf
	}
	for k := m - 1; k >= 0; k-- {
		for j := range b {
			cell := k*s.count + j
			cost := prices[cell]
			b[j] = inf
			if cost > peak {
				continue
			}
			for z, edge := range s.steps(j) {
				t := k + int(edge.move)
				v := a[edge.next]
				if t < 0 || t >= m || v == inf {
					continue
				}
				v.area += uint64(cost)
				v.travel += uint64(max(edge.move, -edge.move))
				if v.area < b[j].area || v.area == b[j].area && v.travel < b[j].travel {
					b[j] = v
					prices[cell] = int32(s.offset[j] + z)
				}
			}
		}
		a, b = b, a
	}
	if a[0] == inf {
		panic("unreachable window plan")
	}
	order := make([]int, m)
	j := 0
	for k := range m {
		edge := s.edges[prices[k*s.count+j]]
		order[k], j = k+int(edge.move), int(edge.next)
	}
	return order, a[0]
}
