package coindex

import "math/bits"

// MergeRule decides whether a profitable merge between two singletons
// should be delayed until all higher-priority candidates have been used.
type MergeRule uint8

const (
	MergeGain MergeRule = iota
	MergeGraph
	MergeGuard
)

// Each rank is unique within its current group, but need not be dense.
// An edge stores the cardinality of the pair, saturated at 257.
type mergeState struct {
	cols     [16][]byte
	part     [16]WidePart
	q        [16][16]uint16
	dead     [16]uint16
	seen     [2048]uint32
	slots    [512]uint32
	tmp      []byte
	n, price int
	rule     MergeRule
}

// The two rank bytes address an 8 KiB bitset. Clear only words that
// were modified, including the last word of a failed extension.
func (s *mergeState) count(u, v []byte) uint16 {
	var touched [257]uint16
	used, q := 0, uint16(0)
	v = v[:len(u)]
	for i, a := range u {
		b := v[i]
		k := uint16(a)<<3 | uint16(b>>5)
		old := s.seen[k]
		bit := uint32(1) << (b & 31)
		if old&bit != 0 {
			continue
		}
		if old == 0 {
			touched[used] = k
			used++
		}
		s.seen[k] = old | bit
		q++
		if q == 257 {
			break
		}
	}
	for _, k := range touched[:used] {
		s.seen[k] = 0
	}
	return q
}

// Joint IDs are assigned only for a pair already known to fit.
// Comparing the full key on a collision also handles key 0xffff.
func (s *mergeState) labelPair(i, j int) {
	clear(s.slots[:])
	q := uint32(0)
	u, v := s.cols[i], s.cols[j]
	for t, a := range u {
		key := uint32(a)<<8 | uint32(v[t])
		at := key * 0x9e3779b1 >> 23
		for {
			word := s.slots[at]
			if word == 0 {
				word = (key+1)<<8 | q
				s.slots[at] = word
				q++
			}
			if word>>8 == key+1 {
				s.tmp[t] = byte(word)
				break
			}
			at = (at + 1) & 511
		}
	}
}

// A singleton pair with no extension cannot acquire one later by
// combining other groups. The same monotonicity holds for the graph
// test, which requires only the other two edges of a triangle to fit.
// labelled tells the caller whether the exact probe already built IDs.
func (s *mergeState) extends(i, j int) (ok, labelled bool) {
	uv := int(s.q[i][j])
	for k, p := range s.part[:s.n] {
		if k == i || k == j || p.Mask == 0 || s.q[i][k] > 256 || s.q[j][k] > 256 {
			continue
		}
		if s.rule == MergeGraph || uv*int(p.Q) <= 256 ||
			int(s.q[i][k])*int(s.part[j].Q) <= 256 ||
			int(s.q[j][k])*int(s.part[i].Q) <= 256 {
			return true, labelled
		}
		if !labelled {
			s.labelPair(i, j)
			labelled = true
		}
		if s.count(s.tmp, s.cols[k]) <= 256 {
			return true, true
		}
	}
	return false, labelled
}

func mergeWeight(mask, q uint16) int {
	return (12*bits.OnesCount16(mask) + 1) * int(q)
}

// Groups are stored at their minimum index. Iterate candidate pairs
// in tie order. Only test an extension for the current best candidate.
func (s *mergeState) choose() (int, int, bool) {
	for {
		deferredI, deferredJ, deferredGain := -1, -1, 0
		a, b, best := -1, -1, 0
		for i, u := range s.part[:s.n] {
			if u.Mask == 0 {
				continue
			}
			base := s.price + mergeWeight(u.Mask, u.Q)
			for j := i + 1; j < s.n; j++ {
				v := s.part[j]
				if v.Mask == 0 || s.q[i][j] > 256 {
					continue
				}
				gain := base + mergeWeight(v.Mask, v.Q) - mergeWeight(u.Mask|v.Mask, s.q[i][j])
				if s.dead[i]&(1<<j) != 0 {
					if gain > deferredGain {
						deferredI, deferredJ, deferredGain = i, j, gain
					}
				} else if gain > best {
					a, b, best = i, j, gain
				}
			}
		}
		if a < 0 {
			return deferredI, deferredJ, false
		}
		if s.rule == MergeGain || bits.OnesCount16(s.part[a].Mask|s.part[b].Mask) > 2 {
			return a, b, false
		}
		if ok, labelled := s.extends(a, b); ok {
			return a, b, labelled
		}
		s.dead[a] |= 1 << b
	}
}

func (s *mergeState) combine(i, j int, labelled bool) {
	if !labelled {
		s.labelPair(i, j)
	}
	s.cols[i], s.tmp = s.tmp, s.cols[i]
	s.part[i] = WidePart{s.part[i].Mask | s.part[j].Mask, s.q[i][j]}
	s.part[j] = WidePart{}
	s.dead[i] = 0
	for k, p := range s.part[:s.n] {
		if k == i || p.Mask == 0 {
			continue
		}
		s.dead[k] &^= 1 << i
		// A projection already too wide can be rejected without rescanning.
		q := uint16(257)
		if s.q[i][k] <= 256 && s.q[j][k] <= 256 {
			q = s.count(s.cols[i], s.cols[k])
		}
		s.q[i][k], s.q[k][i] = q, q
	}
}

// MergeWide makes irreversible positive-gain merges with the Operations
// cost. Unlike SolveWide, it requires no array indexed by all subsets.
// The scratch matrix contains n columns of m byte ranks plus one temporary.
func MergeWide(rows []byte, n int, rule MergeRule) (WidePlan, bool) {
	if n < 1 || n > 16 || len(rows) == 0 || len(rows)%n != 0 || rule > MergeGuard {
		return WidePlan{}, false
	}
	m := len(rows) / n
	if len(rows) > int(^uint(0)>>1)-m {
		return WidePlan{}, false
	}
	var s mergeState
	s.n, s.rule, s.price = n, rule, min(maxCharge, 6*min(maxCharge, m))
	scratch := make([]byte, len(rows)+m)
	s.tmp = scratch[len(rows):]
	for j := range n {
		col := scratch[j*m : (j+1)*m : (j+1)*m]
		var used [256]bool
		var q uint16
		for i := range col {
			val := rows[i*n+j]
			col[i] = val
			if !used[val] {
				used[val] = true
				q++
			}
		}
		s.part[j] = WidePart{1 << j, q}
		s.cols[j] = col
		for k := 0; k < j; k++ {
			count := s.count(s.cols[k], col)
			s.q[j][k], s.q[k][j] = count, count
		}
	}
	for {
		i, j, labelled := s.choose()
		if i < 0 {
			break
		}
		s.combine(i, j, labelled)
	}
	var plan WidePlan
	for _, p := range s.part[:n] {
		if p.Mask != 0 {
			plan.Parts[plan.Count] = p
			plan.Count++
		}
	}
	return plan, true
}
