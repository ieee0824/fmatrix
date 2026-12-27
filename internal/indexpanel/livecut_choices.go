//go:build !armprobe || choiceprobe

package indexpanel

import "math/bits"

// A support is a set of signed *initial* terms, not original columns.
// Terms of an actual source row are disjoint, even with a signed tree.
// Supports stay disjoint when replacing a pair in that row.
type cutSupport [4]uint64

func (a cutSupport) join(b cutSupport) (cutSupport, bool) {
	for i := range a {
		if a[i]&b[i] != 0 {
			return cutSupport{}, false
		}
		a[i] |= b[i]
	}
	return a, true
}

func (a cutSupport) without(b cutSupport) (cutSupport, bool) {
	for i := range a {
		if b[i]&^a[i] != 0 {
			return cutSupport{}, false
		}
		a[i] ^= b[i]
	}
	return a, true
}

// The reconstruction does not add new live slots. A gate may choose
// only inputs available at its original time, before writing its byte.
// Logical IDs 0..255 name the initial slots and 256+i names gate i.
type cutOption struct{ x, y uint16 }
type cutGoal struct{ first, end int }
type cutRequired [8]uint64 // RecutMany uses <=255 rules, fixed width <=512.

func (m cutRequired) count() int {
	n := 0
	for _, x := range m {
		n += bits.OnesCount64(x)
	}
	return n
}

func (m *cutRequired) set(i int)      { m[i>>6] |= 1 << uint(i&63) }
func (m *cutRequired) has(i int) bool { return m[i>>6]>>uint(i&63)&1 != 0 }

func (m *cutRequired) include(z *cutRequired) {
	for i := range m {
		m[i] |= z[i]
	}
}

func (m *cutRequired) holds(p cutOption) bool {
	return (p.x < 256 || m.has(int(p.x)-256)) && (p.y < 256 || m.has(int(p.y)-256))
}

type cutProblem struct {
	physical            []byte
	pairs               []cutOption
	gates               []cutGoal
	terminal            []cutGoal
	byRow               map[uint16]int
	must                []cutRequired
	goal                cutRequired
	best                cutRequired
	lower, upper, nodes int
	limited             bool
}

func (s *cutProblem) addInputs(m *cutRequired, p cutOption) {
	if p.x >= 256 {
		m.include(&s.must[p.x-256])
	}
	if p.y >= 256 {
		m.include(&s.must[p.y-256])
	}
}

// Forbidding one rule, the two subexpressions can still be built
// together exactly when each can be built separately: at every retained
// time write the same value, selecting any one feasible decomposition.
func (s *cutProblem) intersection(g cutGoal) (m cutRequired) {
	s.addInputs(&m, s.pairs[g.first])
	for _, p := range s.pairs[g.first+1 : g.end] {
		var z cutRequired
		s.addInputs(&z, p)
		for i := range m {
			m[i] &= z[i]
		}
	}
	return
}

type cutSlots struct {
	name   [256]uint16
	part   [256]cutSupport
	active [256]bool
	lookup map[cutSupport]byte
}

func (v *cutSlots) put(d byte, id uint16, s cutSupport) bool {
	if v.active[d] {
		delete(v.lookup, v.part[d])
	}
	// Fail closed even if a future learner creates duplicate supports.
	if _, dup := v.lookup[s]; dup {
		return false
	}
	v.lookup[s] = d
	v.active[d], v.name[d], v.part[d] = true, id, s
	return true
}

func (v *cutSlots) choices(s *cutProblem, a, b byte, row bool) (cutGoal, cutSupport, bool) {
	var g cutGoal
	sum, ok := v.part[a].join(v.part[b])
	if !ok || !v.active[a] || !v.active[b] {
		return g, sum, false
	}
	g.first = len(s.pairs)
	s.pairs = append(s.pairs, cutOption{v.name[a], v.name[b]})
	// Iterate in slot order for reproducibility. Each sum is the
	// disjoint union of two supports, including an optional empty
	// support in a final two-byte row only.
	for j := range v.part {
		x := byte(j)
		if !v.active[x] || x == a || x == b || !row && v.part[x] == (cutSupport{}) {
			continue
		}
		ySet, ok := sum.without(v.part[x])
		if !ok {
			continue
		}
		y, found := v.lookup[ySet]
		if !found || y <= x || !row && ySet == (cutSupport{}) {
			continue
		}
		s.pairs = append(s.pairs, cutOption{v.name[x], v.name[y]})
	}
	g.end = len(s.pairs)
	return g, sum, true
}

func cutRowKey(a, b byte) uint16 {
	if a == 128 {
		a = 0
	}
	if b == 128 {
		b = 0
	}
	return uint16(min(a, b))<<8 | uint16(max(a, b))
}

func newCutProblem(program, rows []byte, width int, reroute bool) *cutProblem {
	n := len(program) / 3
	if n == 0 || n > 512 {
		return nil
	}
	s := &cutProblem{
		physical: make([]byte, n+256),
		gates:    make([]cutGoal, n),
		must:     make([]cutRequired, n),
		pairs:    make([]cutOption, 0, n),
		upper:    n,
	}
	needed := liveInitial(rows, program, width)
	var v cutSlots
	v.lookup = make(map[cutSupport]byte, 256)
	for j, ok := range needed {
		s.physical[j] = byte(j)
		if !ok {
			continue
		}
		var singleton cutSupport
		singleton[j>>6] = 1 << uint(j&63)
		if !v.put(byte(j), uint16(j), singleton) {
			return nil
		}
	}
	for i := range n {
		d, a, b := program[3*i], program[3*i+1], program[3*i+2]
		g, z, ok := v.choices(s, a, b, false)
		if !ok || !v.put(d, uint16(i+256), z) {
			return nil
		}
		s.physical[i+256] = d
		s.gates[i] = g
		s.must[i] = s.intersection(g)
		s.must[i].set(i)
		s.best.set(i)
	}
	if reroute && width == 2 {
		if !v.put(0, 0, cutSupport{}) {
			return nil
		}
		s.byRow = make(map[uint16]int)
		for len(rows) > 0 {
			key := cutRowKey(rows[0], rows[1])
			rows = rows[2:]
			if _, seen := s.byRow[key]; seen || key == 0 {
				continue
			}
			g, _, ok := v.choices(s, byte(key>>8), byte(key), true)
			if !ok {
				return nil
			}
			s.byRow[key] = len(s.terminal)
			s.terminal = append(s.terminal, g)
			m := s.intersection(g)
			s.goal.include(&m)
		}
	} else {
		for j, ok := range liveInitial(rows, nil, width) {
			if !ok {
				continue
			}
			if !v.active[j] {
				return nil
			}
			if x := v.name[j]; x >= 256 {
				s.goal.include(&s.must[x-256])
			}
		}
	}
	s.lower = s.goal.count()
	return s
}

func (s *cutProblem) find(g cutGoal, m *cutRequired) (cutOption, bool) {
	for _, p := range s.pairs[g.first:g.end] {
		if m.holds(p) {
			return p, true
		}
	}
	return cutOption{}, false
}

// Return the narrowest unresolved choice. A reached singleton can
// never fail since m contains the intersection for every reached goal.
func (s *cutProblem) open(m *cutRequired) (cutGoal, bool) {
	best := cutGoal{}
	n := 1 << 20
	for i := range s.gates {
		g := s.gates[i]
		if !m.has(i) || g.end-g.first >= n || g.end-g.first == 1 {
			continue
		}
		if _, ok := s.find(g, m); ok {
			continue
		}
		best, n = g, g.end-g.first
		if n == 2 {
			return best, true
		}
	}
	for _, g := range s.terminal {
		if g.end-g.first >= n || g.end-g.first == 1 {
			continue
		}
		if _, ok := s.find(g, m); ok {
			continue
		}
		best, n = g, g.end-g.first
		if n == 2 {
			return best, true
		}
	}
	return best, n != 1<<20
}

// Depth is bounded by the number of rules. Every descent adds at
// least one new bit. The node limit only affects the optimality claim.
func (s *cutProblem) solve(m cutRequired, budget int) {
	if m.count() >= s.upper || s.upper == s.lower {
		return
	}
	if s.nodes >= budget {
		s.limited = true
		return
	}
	s.nodes++
	g, ok := s.open(&m)
	if !ok {
		s.best, s.upper = m, m.count()
		return
	}
	// Try a small immediate extension first. Use constant space per
	// depth instead of sorting and saving every child mask.
	k, least := g.first, 513
	for i := g.first; i < g.end; i++ {
		x := m
		s.addInputs(&x, s.pairs[i])
		if n := x.count(); n < least {
			k, least = i, n
		}
	}
	if least >= s.upper {
		return
	}
	child := m
	s.addInputs(&child, s.pairs[k])
	s.solve(child, budget)
	for i := g.first; i < g.end && s.upper > s.lower && !s.limited; i++ {
		if i == k {
			continue
		}
		child = m
		s.addInputs(&child, s.pairs[i])
		s.solve(child, budget)
	}
}

func (s *cutProblem) exact() bool { return !s.limited || s.lower == s.upper }

// The original encoding of a fixed-width row selects a root constant
// by comparing its first and last slots. Preserve that bit, even when
// the current plan happens to use a single common constant.
func (s *cutProblem) emit(p *LiveCutPlan) {
	if s.upper == len(s.gates) {
		return
	}
	start := p.start()
	rows := p.data[start+3*len(s.gates):]
	out := p.data[start:]
	for i, g := range s.gates {
		if !s.best.has(i) {
			continue
		}
		opt, ok := s.find(g, &s.best)
		if !ok {
			panic("incomplete cut gate")
		}
		out[0], out[1], out[2] = s.physical[256+i], s.physical[opt.x], s.physical[opt.y]
		out = out[3:]
	}
	if s.byRow != nil {
		for j := 0; j < len(rows); j += 2 {
			key := cutRowKey(rows[j], rows[j+1])
			if key == 0 {
				continue
			}
			g := s.terminal[s.byRow[key]]
			if s.best.holds(s.pairs[g.first]) {
				continue
			}
			opt, ok := s.find(g, &s.best)
			if !ok {
				panic("incomplete cut row")
			}
			a, b := s.physical[opt.x], s.physical[opt.y]
			if (a < b) != (rows[j] < rows[j+1]) {
				a, b = b, a
			}
			rows[j], rows[j+1] = a, b
		}
	}
	copy(out, rows)
	p.data[9], p.data[10] = byte(s.upper), byte(s.upper>>8)
	p.data = p.data[:start+3*s.upper+len(rows)]
}

func (p *LiveCutPlan) choose(reroute bool, budget int) *cutProblem {
	if p.Rules() == 0 {
		return nil
	}
	start := p.start()
	end := start + 3*p.Rules()
	s := newCutProblem(p.data[start:end], p.data[end:], p.Width(), reroute)
	if s != nil {
		s.solve(s.goal, budget)
		s.emit(p)
	}
	return s
}

// PackChoiceCut replaces additions by alternative disjoint decompositions
// available at the same instruction. Rerouting can also replace the final
// operands on width-two rows. The call never increases encoded length.
// The return value 'optimal' applies to this restricted search only.
func PackChoiceCut(a []int8, m, k int, mode RecutMode, rebase, reroute bool) (plan *LiveCutPlan, optimal bool, err error) {
	p, err := PackLiveCut(a, m, k, mode, rebase)
	if err != nil {
		return nil, false, err
	}
	s := p.choose(reroute, 4096)
	return p, (s == nil && p.Rules() == 0) || (s != nil && s.exact()), nil
}
