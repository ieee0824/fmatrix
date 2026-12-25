package rankpack

import (
	"math/bits"
	"slices"
)

// GapCycle describes the exact largest R-C over subsets of a line with
// a given number of integer positions (one more than its width). If t is
// at least Start, the answer at t+Period is the answer at t plus Gain.
// The proof compares every state at CheckedFrom and CheckedFrom+CheckedPeriod.
type GapCycle struct {
	Start, Period, Gain                int
	States, CheckedFrom, CheckedPeriod int
	Prefix                             []uint32
}

// At returns the exact maximum gap for the indicated number of positions.
func (c GapCycle) At(positions uint64) uint64 {
	if positions < uint64(c.Start) {
		return uint64(c.Prefix[positions])
	}
	t := positions - uint64(c.Start)
	return t/uint64(c.Period)*uint64(c.Gain) + uint64(c.Prefix[uint64(c.Start)+t%uint64(c.Period)])
}

// A GapMachine is reusable scratch space for small rank limits. It builds
// the two right-to-left greedy scans as one deterministic finite automaton.
// The returned curves do not alias this workspace. Use one machine per worker.
type GapMachine struct {
	keys           []uint32
	ids            []int32
	states         []uint32
	edges          [][2]uint32
	r, c           []uint32
	a, b, snapshot []int32
}

// Intern a pair of masks. The high 16 bits are the available points of
// the unrestricted greedy scan, the low 16 bits the consecutive scan.
func (m *GapMachine) intern(key uint32) uint32 {
	if 2*len(m.states) >= len(m.ids) {
		size := max(1024, 2*len(m.ids))
		m.keys, m.ids = make([]uint32, size), make([]int32, size)
		for i, old := range m.states {
			j := gapSlot(old) & (size - 1)
			for m.ids[j] != 0 {
				j = (j + 1) & (size - 1)
			}
			m.ids[j], m.keys[j] = int32(i+1), old
		}
	}
	mask := len(m.ids) - 1
	i := gapSlot(key) & mask
	for m.ids[i] != 0 {
		if m.keys[i] == key {
			return uint32(m.ids[i] - 1)
		}
		i = (i + 1) & mask
	}
	m.states = append(m.states, key)
	m.keys[i], m.ids[i] = key, int32(len(m.states))
	return uint32(len(m.states) - 1)
}

func gapSlot(x uint32) int {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	return int(x)
}

// A mask's bit j records a point j+1 positions to the right of the
// candidate. A successful pick maximizes each position from the last
// rank down. Return the shifted mask, with a new low bit on failure.
func take(mask uint32, limits []uint32) uint32 {
	left, rest := mask, mask
	for j := len(limits) - 1; j >= 0; j-- {
		choices := left & ((1 << limits[j]) - 1)
		if choices == 0 {
			return mask<<1 | 1
		}
		bit := uint32(1) << (bits.Len32(choices) - 1)
		left &= bit - 1
		rest ^= bit
	}
	return rest << 1
}

func (m *GapMachine) build(limits []uint32) {
	size := 1 << limits[len(limits)-1]
	mask := uint32(size - 1)
	m.r = slices.Grow(m.r[:0], size)[:size]
	m.c = slices.Grow(m.c[:0], size)[:size]
	for j := range size {
		v := uint32(j)
		r := take(v, limits)
		m.r[j] = r & mask
		// At most k-1 closest available points. With exactly k-1
		// candidates the unrestricted pick succeeds iff all fit.
		c := v<<1 | 1
		if bits.OnesCount32(v) == len(limits) {
			if r&1 == 0 {
				c = 0
			} else {
				c ^= uint32(1) << bits.Len32(v)
			}
		}
		m.c[j] = c & mask
	}
	m.states, m.edges = m.states[:0], m.edges[:0]
	clear(m.ids)
	m.intern(0)
	for i := 0; i < len(m.states); i++ {
		s := m.states[i]
		u, v := s>>16, s&65535
		empty := m.intern((u<<1&mask)<<16 | v<<1&mask)
		x, y := m.r[u], m.c[v]
		present := m.intern(x<<16 | y)
		// 1 + new unrestricted group - new consecutive group.
		gain := uint32(2) - (x & 1)
		if y == 0 {
			gain--
		}
		m.edges = append(m.edges, [2]uint32{empty, present<<2 | gain})
	}
}

// Analyze proves a periodic continuation by exact vector equality. It
// accepts last distances through 15. A false result is inconclusive,
// including when maxSteps was too low. No empirical extrapolation.
func (m *GapMachine) Analyze(limits []uint32, maxSteps int) (GapCycle, bool) {
	if maxSteps < 1 || maxSteps > 1<<24 {
		panic("rankpack: invalid cycle budget")
	}
	if _, ok := FirstGap(limits); !ok {
		return GapCycle{Period: 1, CheckedPeriod: 1, Prefix: []uint32{0}}, true
	}
	if limits[len(limits)-1] > 15 {
		return GapCycle{}, false
	}
	m.build(limits)
	n := len(m.states)
	m.a = slices.Grow(m.a[:0], n)[:n]
	m.b = slices.Grow(m.b[:0], n)[:n]
	m.snapshot = slices.Grow(m.snapshot[:0], n)[:n]
	cur, next, snap := m.a, m.b, m.snapshot
	clear(cur)
	clear(snap)
	values := []uint32{0}
	base := 0
	for t := 1; t <= maxSteps; t++ {
		for i, e := range m.edges {
			next[i] = max(cur[e[0]], cur[e[1]>>2]+int32(e[1]&3)-1)
		}
		cur, next = next, cur
		values = append(values, uint32(cur[0]))
		delta := cur[0] - snap[0]
		if delta > 0 && offsetEqual(cur, snap, delta) {
			return reduceCycle(values, base, t-base, n), true
		}
		// Doubling checkpoints need just one saved vector. Start at
		// the end of a full window to avoid many tiny early intervals.
		if t == 16 || (base > 0 && t == base*2) {
			copy(snap, cur)
			base = t
		}
	}
	return GapCycle{}, false
}

func offsetEqual(a, b []int32, delta int32) bool {
	for i, v := range a {
		if v != b[i]+delta {
			return false
		}
	}
	return true
}

// Example returns positions attaining the exact maximum gap. Keep one bit
// per state per decision until the proved vector period, then reuse it.
// The vector period may exceed the period of the empty-state answer.
func (m *GapMachine) Example(limits []uint32, positions, maxSteps int) ([]uint32, bool) {
	if positions < 0 || positions > 1<<24 {
		panic("rankpack: invalid witness length")
	}
	c, ok := m.Analyze(limits, maxSteps)
	if !ok || c.At(uint64(positions)) == 0 {
		return nil, ok
	}
	steps := min(positions, c.CheckedFrom+c.CheckedPeriod)
	words := (c.States + 63) / 64
	if uint64(words)*uint64(steps) > 1<<24 {
		return nil, false
	}
	pick := make([]uint64, words*steps)
	cur, next := m.a, m.b
	clear(cur)
	for t := 0; t < steps; t++ {
		for i, e := range m.edges {
			x, y := cur[e[0]], cur[e[1]>>2]+int32(e[1]&3)-1
			next[i] = max(x, y)
			if y > x {
				pick[t*words+i/64] |= 1 << (i % 64)
			}
		}
		cur, next = next, cur
	}
	var points []uint32
	s := 0
	for j := positions - 1; j >= 0; j-- {
		t := j
		if t >= c.CheckedFrom {
			t = c.CheckedFrom + (t-c.CheckedFrom)%c.CheckedPeriod
		}
		if pick[t*words+s/64]>>(s%64)&1 == 0 {
			s = int(m.edges[s][0])
		} else {
			points = append(points, uint32(j))
			s = int(m.edges[s][1] >> 2)
		}
	}
	slices.Reverse(points)
	return points, true
}

func reduceCycle(values []uint32, base, span, n int) GapCycle {
	// A periodic difference sequence can have a shorter primitive
	// period than the full value vector. Only divisors need testing.
	p := span
	for step := 1; step < span; step++ {
		if span%step != 0 {
			continue
		}
		match := true
		for i := base + step + 1; i <= base+span; i++ {
			if values[i]-values[i-1] != values[i-step]-values[i-step-1] {
				match = false
				break
			}
		}
		if match {
			p = step
			break
		}
	}
	start := base
	for start > 0 && values[start]-values[start-1] == values[start+p]-values[start+p-1] {
		start--
	}
	return GapCycle{Start: start, Period: p, Gain: int(values[start+p] - values[start]),
		States: n, CheckedFrom: base, CheckedPeriod: span, Prefix: slices.Clone(values[:start+p])}
}
