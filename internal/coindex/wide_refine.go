package coindex

// The first child of each old class retains its ID. Only extra children
// require new IDs, always allocated at the end. Along a DFS path, all
// live reverse maps therefore occupy disjoint slices of the same 255 bytes.
type splitRanks struct {
	wideCore
	parent  [255]byte
	first   [256]byte
	seen    [8]uint32
	second  [255]byte
	slots   [512]byte
	scanned uint64
}

// count may reach 256, but the 255 non-primary slots have IDs 1..255.
// Return the smallest prefix interval containing all changed rank bytes.
func (s *splitRanks) refine(col, oldCount, cap int) (q, first, last int) {
	clear(s.seen[:])
	clear(s.slots[:])
	q = oldCount
	first = s.m
	for i, old := range s.rank {
		v := s.rows[i*s.n+col]
		block, bit := old>>5, uint32(1)<<(old&31)
		if s.seen[block]&bit == 0 {
			s.seen[block] |= bit
			s.first[old] = v
			continue
		}
		if s.first[old] == v {
			continue
		}
		idx := (uint32(old)<<8 | uint32(v)) * 0x9e3779b1 >> 23
		for {
			id := s.slots[idx]
			if id == 0 {
				if q == cap {
					s.stats.Visited += uint64(i + 1)
					return 0, first, last
				}
				id = byte(q)
				s.slots[idx] = id
				s.parent[id-1] = old
				s.second[id-1] = v
				q++
			}
			if s.parent[id-1] == old && s.second[id-1] == v {
				s.rank[i] = id
				first = min(i, first)
				last = i + 1
				break
			}
			idx = (idx + 1) & 511
		}
	}
	s.stats.Visited += uint64(s.m)
	return q, first, last
}

func (s *splitRanks) grow(prefix, upper, depth, oldCount int) {
	for j := 0; j < upper; j++ {
		mask := prefix | 1<<j
		lo, hi := s.bounds(mask)
		if lo > hi {
			continue
		}
		s.stats.Probed++
		q, first, last := s.refine(j, oldCount, hi)
		if q != 0 {
			s.stats.Admitted++
			hi = min(hi, q+(s.charge+s.gamma*q-1)/(s.beta*(depth+1)))
			s.cells[mask] = label(q, hi)
			if depth+1 < s.limit && j > 0 {
				s.grow(mask, j, depth+1, q)
			}
		}
		if first < last {
			changed := 0
			for i, id := range s.rank[first:last] {
				if int(id) >= oldCount {
					s.rank[first+i] = s.parent[id-1]
					changed++
				}
			}
			s.scanned += uint64(last - first)
			s.stats.Rewound += uint64(changed)
		}
	}
}

// SolveWideSplit returns the same optimal cover as SolveWide with
// inherited IDs. The extra count reports rank slots inspected on ascent,
// while WideStats.Rewound records only actual restores.
func SolveWideSplit(rows []byte, n, limit int, obj Objective) (WidePlan, WideStats, uint64, bool) {
	var s splitRanks
	if !s.start(rows, n, limit, obj) {
		return WidePlan{}, WideStats{}, 0, false
	}
	s.stats.RankBytes = s.m + len(s.parent)
	s.grow(0, n, 0, 1)
	p, st, ok := s.finish()
	return p, st, s.scanned, ok
}
