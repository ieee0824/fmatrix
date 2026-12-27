package coindex

import "math/bits"

// WidePart is a single byte-addressable dictionary, covering up to
// sixteen input bytes. Q includes the empty word if it was observed.
type WidePart struct {
	Mask uint16
	Q    uint16
}

type WidePlan struct {
	Parts [MaxGroups]WidePart
	Count int
}

// WideStats excludes the caller's byte matrix. RankBytes counts a single
// row code vector plus the reverse labels retained across recursion.
type WideStats struct {
	Probed, Admitted, States, Edges    int
	Visited, Rewound                   uint64
	RankBytes, CellsBytes, ScoresBytes int
}

// The high byte records the slack before a proper superset becomes
// dominated. 0 means forbidden. The largest value is 1 + 255*256.
func label(q, ceiling int) uint16 {
	return uint16(q + (ceiling-q)*256)
}
func support(x uint16) int { return int(byte(x-1)) + 1 }
func ceiling(x uint16) int { return support(x) + int((x-1)>>8) }

type wideCore struct {
	n, m, limit         int
	charge, beta, gamma int
	rows                []byte
	rank                []byte
	cells               []uint16
	values              []uint32
	stats               WideStats
}

type wide struct {
	wideCore
	table [512]uint32
	undo  [16][256]byte
}

// refine numbers (parent rank, new source byte) pairs in order of first
// occurrence. Exactly the prefix preceding a rejected word is changed.
func (s *wide) refine(col, depth, cap int) (q, changed int) {
	clear(s.table[:])
	for i, old := range s.rank {
		key := uint32(old)<<8 | uint32(s.rows[i*s.n+col])
		tag := (key + 1) << 8
		at := key * 0x9e3779b1 >> 23
		for {
			word := s.table[at]
			if word == 0 {
				if q == cap {
					s.stats.Visited += uint64(i + 1)
					return 0, i
				}
				word = tag | uint32(q)
				s.table[at] = word
				s.undo[depth][q] = old
				q++
			}
			if word>>8 == key+1 {
				s.rank[i] = byte(word)
				break
			}
			at = (at + 1) & 511
		}
	}
	s.stats.Visited += uint64(s.m)
	return q, s.m
}

func (s *wideCore) bounds(mask int) (int, int) {
	lo, hi := 1, 256
	if mask&(mask-1) != 0 {
		for rem := mask; rem != 0; rem &= rem - 1 {
			prev := s.cells[mask^(rem&-rem)]
			if prev == 0 {
				hi = 0
				break
			}
			lo = max(lo, support(prev))
			hi = min(hi, ceiling(prev))
		}
	}
	return lo, hi
}

// Children add a lower bit. Siblings are visited in ascending order.
// Thus every immediate subset of a mask already has its final entry.
func (s *wide) grow(prefix, upper, depth int) {
	for j := 0; j < upper; j++ {
		mask := prefix | 1<<j
		lo, hi := s.bounds(mask)
		if lo > hi {
			continue
		}
		s.stats.Probed++
		q, changed := s.refine(j, depth, hi)
		if q != 0 {
			s.stats.Admitted++
			// If C(S) <= beta*|S|*Q(U), a strict superset U cannot
			// win against S plus U\S, including the preferred tie.
			hi = min(hi, q+(s.charge+s.gamma*q-1)/(s.beta*(depth+1)))
			s.cells[mask] = label(q, hi)
			if depth+1 < s.limit && j > 0 {
				s.grow(mask, j, depth+1)
			}
		}
		restore := &s.undo[depth]
		for i, v := range s.rank[:changed] {
			s.rank[i] = restore[v]
		}
		s.stats.Rewound += uint64(changed)
	}
}

func prefers(a, b int) bool {
	if d := bits.OnesCount(uint(a)) - bits.OnesCount(uint(b)); d != 0 {
		return d < 0
	}
	first := (a ^ b) & -(a ^ b)
	return a&first != 0
}

// Only the initial state can contain the lowest source byte. Reuse the
// same array for all other masks by shifting out that bit.
func (s *wideCore) step(mask int) (int, int) {
	pivot := mask & -mask
	rest := mask ^ pivot
	best, chosen := int(1<<30), 0
	for sub := rest; ; sub = (sub - 1) & rest {
		part := sub | pivot
		if word := s.cells[part]; word != 0 {
			s.stats.Edges++
			value := s.charge + (s.beta*bits.OnesCount(uint(part))+s.gamma)*support(word)
			if value <= best {
				next := rest ^ sub
				if s.values[next>>1] == 0 {
					tail, _ := s.step(next)
					s.stats.States++
					s.values[next>>1] = uint32(tail + 1)
				}
				value += int(s.values[next>>1]) - 1
				if value < best || value == best && prefers(part, chosen) {
					chosen, best = part, value
				}
			}
		}
		if sub == 0 {
			break
		}
	}
	return best, chosen
}

// SolveWide finds the exact minimum of C(S)=alpha+(beta*|S|+gamma)Q(S)
// on contiguous byte rows. Operations uses (6m,12,1), Storage (m+4,1,8).
// A part may contain at most limit source bytes and 256 observed words.
// No operation changes rows. Stats count reconstruction edge checks too.
func SolveWide(rows []byte, n, limit int, obj Objective) (WidePlan, WideStats, bool) {
	var s wide
	if !s.start(rows, n, limit, obj) {
		return WidePlan{}, WideStats{}, false
	}
	s.stats.RankBytes = s.m + len(s.undo)*len(s.undo[0])
	s.grow(0, n, 0)
	return s.finish()
}

func (s *wideCore) start(rows []byte, n, limit int, obj Objective) bool {
	if !s.initCells(rows, n, limit, obj) {
		return false
	}
	s.rank = make([]byte, s.m)
	return true
}

func (s *wideCore) initCells(rows []byte, n, limit int, obj Objective) bool {
	if n < 1 || n > 16 || len(rows) == 0 || len(rows)%n != 0 || limit < 1 || limit > 16 ||
		obj != Operations && obj != Storage {
		return false
	}
	m := len(rows) / n
	*s = wideCore{n: n, m: m, limit: min(limit, n), rows: rows}
	s.charge, s.beta, s.gamma = min(maxCharge, 6*min(maxCharge, m)), 12, 1
	if obj == Storage {
		s.charge, s.beta, s.gamma = min(maxCharge, m)+4, 1, 8
	}
	s.cells = make([]uint16, 1<<n)

	s.stats.CellsBytes = len(s.cells) * 2
	return true
}

func (s *wideCore) finish() (WidePlan, WideStats, bool) {
	var p WidePlan
	n := s.n
	s.values = make([]uint32, 1<<(n-1))
	s.stats.ScoresBytes = len(s.values) * 4
	s.values[0] = 1
	s.stats.States = 2
	for mask := (1 << n) - 1; mask != 0; {
		_, part := s.step(mask)
		p.Parts[p.Count] = WidePart{uint16(part), uint16(support(s.cells[part]))}
		p.Count++
		mask ^= part
	}
	return p, s.stats, true
}
