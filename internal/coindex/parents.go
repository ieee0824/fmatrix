package coindex

import "math/bits"

type ParentRule uint8

const (
	ParentPlain    ParentRule = iota // scalar projection without a witness
	ParentPrevious                   // one preceding row
	ParentOne                        // one maximum-agreement row
	ParentTwo                        // maximize uniform subset coverage
)

type ParentStats struct {
	FrontierStats
	Candidates, Hashed uint64
}

type witnessSearch struct {
	frontier
	candidates, hashed uint64
	parents            []uint32
}

// The low 7 bits in each lane cannot carry across a byte. Including
// the original high bit leaves exactly the nonzero byte positions.
func changedBytes(x uint32) uint16 {
	hi := (((x & 0x7f7f7f7f) + 0x7f7f7f7f) | x) & 0x80808080
	return uint16(((hi >> 7) * 0x01020408) >> 24)
}

func differences(a, b *rowKey) uint16 {
	return changedBytes(a[0]^b[0]) | changedBytes(a[1]^b[1])<<4 |
		changedBytes(a[2]^b[2])<<8 | changedBytes(a[3]^b[3])<<12
}

// Among two masks of minimum weight, maximize the size of their union.
// A single minimum cannot be beaten by combining two strictly heavier
// masks, since each covers at most half as many subsets. If the minimum
// is unique, each useful second mask contributes at least half of its
// coverage outside the first, so prefer the lightest such second mask.
func witnessPair(list []uint16, two bool) (uint16, uint16) {
	first, minSize := list[0], 17
	var light [17]uint16
	n := 0
	for _, v := range list {
		d := bits.OnesCount16(v)
		if d < minSize {
			first, minSize, n = v, d, 0
		}
		if d != minSize {
			continue
		}
		if v < first {
			first = v
		}
		if two {
			light[n] = v
			n++
		}
	}
	if !two || first == 0 {
		return first, first
	}
	a, b := first, first
	best := minSize
	for i, x := range light[:n] {
		for _, y := range light[:i] {
			u, v := min(x, y), max(x, y)
			if u == v {
				continue
			}
			k := bits.OnesCount16(u | v)
			if k > best || k == best && (u < a || u == a && v < b) {
				a, b, best = u, v, k
			}
		}
	}
	if best > minSize {
		return a, b
	}
	next := 17
	for _, v := range list {
		if v&first == first {
			continue
		}
		d, u := bits.OnesCount16(v), bits.OnesCount16(v|first)
		if d < next || d == next && (u > best || u == best && v < b) {
			b, next, best = v, d, u
		}
	}
	return first, b
}

func (s *witnessSearch) buildParents(rule ParentRule) {
	if rule == ParentPlain || s.n < 3 {
		return
	}
	s.parents = make([]uint32, s.m)
	s.parents[0] = uint32(s.full) * 0x10001
	if rule == ParentPrevious {
		for i := 1; i < s.m; i++ {
			s.parents[i] = uint32(differences(&s.packed[i], &s.packed[i-1])) * 0x10001
		}
		s.candidates = uint64(s.m - 1)
		return
	}
	s.buildLast(rule == ParentTwo)
}

type lastByColumn [16][256]int

func (s *witnessSearch) buildLast(two bool) {
	var last lastByColumn
	s.extendLast(two, 0, &last, make([]int, s.m))
}

// Any prefix can be extended in place. Later rows never change the
// witnesses for an earlier one. The index records one-based row IDs.
func (s *witnessSearch) extendLast(two bool, from int, last *lastByColumn, stamp []int) {
	var options [17]uint16
	for i := from; i < len(s.parents); i++ {
		n := 0
		if i > 0 {
			stamp[i-1] = i
			options[0] = differences(&s.packed[i], &s.packed[i-1])
			n = 1
		}
		for j, v := range s.rows[i*s.n : (i+1)*s.n] {
			before := last[j][v] - 1
			last[j][v] = i + 1
			if before < 0 || stamp[before] == i {
				continue
			}
			stamp[before] = i
			options[n] = differences(&s.packed[i], &s.packed[before])
			n++
		}
		if n > 0 {
			s.candidates += uint64(n)
			a, b := witnessPair(options[:n], two)
			s.parents[i] = uint32(a) | uint32(b)<<16
		}
	}
}

// The least row with any given key cannot have a matching earlier
// parent. Thus skipping rows never changes the first occurrence order,
// including the stopping row of a 257-key failure.
func (s *witnessSearch) directWords(part int) {
	s.log.Passes++
	s.log.Queries++
	mask := maskKey(part)
	ma, mb, mc, md := mask[0], mask[1], mask[2], mask[3]
	check := uint32(part) * 0x10001
	clear(s.slots[:])
	q, hashed := 0, 0
	for i := range s.packed {
		if i < len(s.parents) {
			w := s.parents[i] & check
			if uint16(w) == 0 || w>>16 == 0 {
				continue
			}
		}
		hashed++
		x := &s.packed[i]
		a, b, c, d := x[0]&ma, x[1]&mb, x[2]&mc, x[3]&md
		h := a ^ bits.RotateLeft32(b, 7) ^ bits.RotateLeft32(c, 13) ^ bits.RotateLeft32(d, 23)
		at := h * 0x9e3779b1 >> 23
		for {
			pos := s.slots[at]
			if pos == 0 {
				if q == 256 {
					s.log.RawRows += uint64(i + 1)
					s.hashed += uint64(hashed)
					s.reject(part)
					return
				}
				dest := &s.reps[q]
				dest[0], dest[1], dest[2], dest[3] = a, b, c, d
				q++
				s.slots[at] = uint16(q)
				break
			}
			old := &s.reps[pos-1]
			if old[0] == a && old[1] == b && old[2] == c && old[3] == d {
				break
			}
			at = (at + 1) & 511
		}
	}
	s.log.RawRows += uint64(s.m)
	s.hashed += uint64(hashed)
	s.log.Accepted++
	s.projectDown(part, q)
}

func (s *witnessSearch) exploreWitnesses(rule ParentRule) {
	s.small()
	s.buildParents(rule)
	s.walk(nil, s.directWords)
}

// SolveParents follows the exact near frontier. A witness may only
// prevent a redundant hash probe. It never decides a group or a cost.
func SolveParents(rows []byte, n int, obj Objective, rule ParentRule) (WidePlan, ParentStats, bool) {
	var s witnessSearch
	if rule > ParentTwo || !s.start(rows, n, 16, obj) {
		return WidePlan{}, ParentStats{}, false
	}
	s.exploreWitnesses(rule)
	plan, st, ok := s.partition()
	return plan, ParentStats{st, s.candidates, s.hashed}, ok
}
