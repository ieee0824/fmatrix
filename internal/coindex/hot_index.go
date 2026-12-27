package coindex

// Up to three times as many input masks as output codes. The extra
// mask identifiers exist only during preparation.
const HotSupport = 768
const hotKnown uint32 = 1 << 31

// One entry per nonempty interval. Low 10 bits: support in 1..768.
// Next 21 bits: number of errors, or its lower bound. There are at
// most 16384*128 bits, with >=256 exact rows when Q>256.
type hotEdges [128 * 129 / 2]uint32

func (g *hotEdges) put(start, end, support, errors int, known bool) {
	v := uint32(errors)<<10 | uint32(support)
	if known {
		v |= hotKnown
	}
	g[voteIndex(start, end)] = v
}

func hotErrors(v uint32) int { return int((v &^ hotKnown) >> 10) }

// The suffix rank of each row is delayed by one bit. As in suffixIndex,
// prepending a bit in colex order only requires a stable two-way split.
// The frequency is needed here too, so count every split, not just its
// presence. No rank refers to a column value outside this row.
type hotIndex struct {
	rank           []uint16
	remap          [2 * HotSupport]uint16
	gap            [HotSupport]byte
	width, classes int
}

type hotRuns struct {
	freq, first, last, next [HotSupport]uint16
	head                    [129]uint16
	// Index 0 is the overflow bucket. Such a class is too large to
	// be outside the first 256. We never charge it to the tail.
	hist [65]uint16
	cap  int
}

func (r *hotRuns) bucket(f uint16) uint16 {
	if int(f) > r.cap {
		return 0
	}
	return f
}

// Delete boundaries between adjacent runs at their common prefix length.
// A boundary j splits runs ending at j-1 and starting at j. Thus the
// outer endpoints are enough to merge all equal-gap boundaries.
func (r *hotRuns) merge(w int) int {
	removed := 0
	for j := r.head[w]; j != 0; j = r.next[j] {
		a, b := r.first[j-1], r.last[j]
		r.first[b], r.last[a] = a, b
		x, y := r.freq[a], r.freq[j]
		r.hist[r.bucket(x)]--
		r.hist[r.bucket(y)]--
		r.hist[r.bucket(x+y)]++
		r.freq[a] = x + y
		removed++
	}
	return removed
}

func (r *hotRuns) tail(q int) int {
	// Every discarded frequency is <= floor(m/257). Otherwise at
	// least 257 patterns would occur more than m times in total.
	left, mass := q-256, 0
	for f := 1; left > 0; f++ {
		take := min(left, int(r.hist[f]))
		mass += take * f
		left -= take
	}
	return mass
}

func (s *hotIndex) extend(old, next []byte, lo, hi byte, end int, g *hotEdges) {
	var count [2 * HotSupport]uint16
	for i, prev := range s.rank {
		v := s.remap[2*int(prev)+int(old[i]>>lo&1)]
		s.rank[i] = v
		count[2*int(v)+int(next[i]>>hi&1)]++
	}

	var edge [2 * HotSupport]uint16
	var common [2 * HotSupport]byte
	var gaps [129]uint16
	n := 0
	for bit := range 2 {
		first := n
		match := byte(s.width)
		for u := range s.classes {
			match = min(match, s.gap[u])
			key := 2*u + bit
			if count[key] == 0 {
				continue
			}
			edge[n] = uint16(key)
			if n != first {
				common[n] = match + 1
			}
			if n != 0 {
				gaps[common[n]]++
			}
			n++
			match = byte(s.width)
		}
	}

	// No extension of an old infeasible suffix can become feasible.
	// Collapse split ranks at the longest remaining width, once.
	width, q := 0, 1
	for w := 1; w <= s.width+1; w++ {
		q += int(gaps[w-1])
		if q > HotSupport {
			break
		}
		width = w
	}
	runs := hotRuns{cap: len(s.rank) / 257}
	last := 0
	for j, key := range edge[:n] {
		if j != 0 && int(common[j]) < width {
			last++
			gap := common[j]
			s.gap[last] = gap
			if gap != 0 {
				runs.next[last] = runs.head[gap]
				runs.head[gap] = uint16(last)
			}
		}
		s.remap[key] = uint16(last)
		runs.freq[last] += count[key]
	}
	s.width, s.classes = width, last+1
	for j, x := range runs.freq[:s.classes] {
		runs.first[j], runs.last[j] = uint16(j), uint16(j)
		runs.hist[runs.bucket(x)]++
	}
	q = s.classes
	for w := width; w >= 1; w-- {
		q -= runs.merge(w)
		g.put(end-w, end, q, runs.tail(q), q <= 256)
	}
}

func (g *hotEdges) scan(packed []byte, m int, ids []byte) {
	s := hotIndex{rank: make([]uint16, m), classes: 1}
	prev := ids[0]
	for j, cur := range ids {
		s.extend(packed[int(prev/8)*m:], packed[int(cur/8)*m:], prev&7, cur&7, j+1, g)
		prev = cur
	}
}
