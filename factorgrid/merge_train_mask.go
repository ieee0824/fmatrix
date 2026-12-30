package factorgrid

import "math/bits"

// A bit represents one physical row and one sample lane. Assign
// the most expensive outer corrections first. A word costs one
// pass over all split trials. Each additional group of 64 saves
// no more than the previous one, even for the final partial group.
type trainMask struct {
	words, width  int
	id            []int32
	delta, active []trainBits
}
type trainBits struct{ first, unequal uint64 }

func (z *trainSweep) pack(cost []uint64, s *MergeTrainStats) {
	s.Corrections = min(s.BinaryExtra, s.OutlierExtra)
	z.outlier = s.OutlierExtra < s.BinaryExtra
	if s.Splits == 0 || s.BinaryExtra <= s.Splits || s.Corrections <= s.Splits {
		return
	}
	order := linearOrder(len(cost), func(i int) uint64 { return ^cost[i] })
	rem := s.BinaryExtra
	count := 0
	for lo := 0; lo < len(order); lo += 64 {
		hi := min(lo+64, len(order))
		if (lo/64 + 1) > twoSideLimit/(z.d+1) {
			break
		}
		var saved uint64
		for _, i := range order[lo:hi] {
			saved += cost[i]
		}
		if saved <= s.Splits {
			break
		}
		rem -= saved
		rem += s.Splits
		if rem < s.Corrections {
			s.Corrections = rem
			count = hi
		}
	}
	if count == 0 {
		return
	}
	for cost[order[count-1]] == 0 {
		count--
	}
	z.outlier = false
	s.Packed = count
	m := &trainMask{words: (count + 63) / 64, width: z.width, id: make([]int32, len(cost))}
	for j, i := range order[:count] {
		m.id[i] = int32(j + 1)
	}
	z.packed = m
}

func (m *trainMask) reset(d int) {
	m.delta = make([]trainBits, m.words*(d+1))
	m.active = make([]trainBits, m.words*d)
}

// Prefix XOR reconstructs the set of representatives with l<=f
// outside the binary window, and the set with P_i != P_r. Flips
// for disjoint gaps are reversible even if the second set is used
// only for some of the live representatives.
func (m *trainMask) start(row, lane, limit int) int {
	if m == nil {
		return -1
	}
	i := int(m.id[row*m.width+lane]) - 1
	if i < 0 {
		return -1
	}
	if limit >= 0 {
		bit := uint64(1) << uint(i%64)
		m.delta[i/64].first ^= bit
		m.delta[(limit+1)*m.words+i/64].first ^= bit
	}
	return i
}

func (m *trainMask) gap(id, a, b int) {
	bit := uint64(1) << uint(id%64)
	m.delta[a*m.words+id/64].unequal ^= bit
	m.delta[(b+1)*m.words+id/64].unequal ^= bit
}

func (m *trainMask) read(r int) {
	for i := 0; i < m.words*r; i++ {
		q := m.delta[i]
		if i >= m.words {
			prior := m.active[i-m.words]
			q.first ^= prior.first
			q.unequal ^= prior.unequal
		}
		m.active[i] = q
	}
}
func (m *trainMask) cancel(l, t int) int64 {
	var n int64
	for i := range m.words {
		a, b := m.active[l*m.words+i], m.active[t*m.words+i]
		n += int64(bits.OnesCount64((a.first &^ a.unequal) & b.unequal))
	}
	return n
}
