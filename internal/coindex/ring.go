package coindex

import "math/bits"

// See docs/COINDEX_RING.md for the lifetime bound and traceback.
const (
	ringWords  = 833
	traceLayer = 10
	traceBase  = ringWords - 72 // four choices per word, at most 286 choices
)

// Half of each Pascal row, laid out statically for targets that skip init.
var ringPascal = [...]uint16{
	1,
	1,
	1, 2,
	1, 3,
	1, 4, 6,
	1, 5, 10,
	1, 6, 15, 20,
	1, 7, 21, 35,
	1, 8, 28, 56, 70,
	1, 9, 36, 84, 126,
	1, 10, 45, 120, 210, 252,
	1, 11, 55, 165, 330, 462,
	1, 12, 66, 220, 495, 792, 924,
	1, 13, 78, 286, 715, 1287, 1716,
	1, 14, 91, 364, 1001, 2002, 3003, 3432,
	1, 15, 105, 455, 1365, 3003, 5005, 6435,
	1, 16, 120, 560, 1820, 4368, 8008, 11440, 12870,
}

func ringChoose(n, k int) int {
	if k > n {
		return 0
	}
	offset := (n + 1) * (n + 1) / 4 // number of entries before row n
	return int(ringPascal[offset+min(k, n-k)])
}

func ringWidth(t int) int {
	if t >= traceLayer {
		return traceBase
	}
	return ringWords
}

type ringSolver struct {
	buf      [ringWords]uint16
	last     [MaxGroups + 1]uint16 // physical address of the last state in each layer
	id       [MaxGroups]uint8      // local bit to original group, largest bit first
	n, price int
	c        *Costs
}

// Local bit positions are reversed. Descending masks therefore visit
// subsets in lexicographic order of their original, increasing IDs.
func ringPrev(mask uint16) uint16 {
	x := mask & (mask + 1) // clear the trailing ones
	if x == 0 {
		return 0
	}
	// Move the next one down and pack it with the cleared ones just below it.
	k := bits.TrailingZeros16(^mask) + 1
	return x&(x-1) | (uint16(1)<<k-1)<<(bits.TrailingZeros16(x)-k)
}

func ringNext(mask uint16, m, t int) uint16 {
	if t != 8 {
		return ringPrev(mask)
	}
	// In the peak layer keep the seven smaller bits together, varying
	// the largest bit first. All these states use the same pair children.
	top := uint16(1) << (bits.Len16(mask) - 1)
	rest := mask ^ top
	if top>>1 > rest {
		return rest | top>>1
	}
	if next := ringPrev(rest); next != 0 {
		return next | 1<<(m-1)
	}
	return 0
}

// ringRank counts states *after* mask in the traversal of this layer.
func ringRank(mask uint16, m, t int) int {
	base, copies := 0, 1
	if t == 8 {
		top := bits.Len16(mask) - 1
		mask ^= 1 << top
		z := bits.Len16(mask) - 1
		mask ^= 1 << z
		// In reverse order count all sets whose second largest bit is
		// below z, then the offset of top among completions of this prefix.
		base = ringChoose(z, t) + (m-z)*ringChoose(z, t-1) + top - z - 1
		copies = m - 1 - z
	}
	rank := 0
	for k := 1; mask != 0; k++ {
		rank += ringChoose(bits.TrailingZeros16(mask), k)
		mask &= mask - 1
	}
	return base + copies*rank
}

func (s *ringSolver) slot(t, rank int) int {
	pos := int(s.last[t]) - rank
	if pos < 0 {
		pos += ringWidth(t)
	}
	return pos
}

func (s *ringSolver) read(mask uint16, t int) int {
	return int(s.buf[s.slot(t, ringRank(mask, (s.n+t)/2, t))])
}

func (s *ringSolver) best(mask uint16, t int) (int, int) {
	i := bits.Len16(mask) - 1
	rest := mask ^ (1 << i)
	a := s.id[i]
	score, pick := s.read(rest, t-1)+int(s.c[a][a]), i
	for z := rest; z != 0; {
		j := bits.Len16(z) - 1
		z ^= 1 << j
		q := int(s.c[a][s.id[j]])
		if q > 0 && q <= 256 {
			if v := s.read(rest^(1<<j), t-2) + q - s.price; v < score {
				score, pick = v, j
			}
		}
	}
	return score, pick
}

func (s *ringSolver) prepare(active uint16) {
	s.n = bits.OnesCount16(active)
	for i := s.n - 1; i >= 0; i-- {
		s.id[i] = uint8(bits.TrailingZeros16(active))
		active &= active - 1
	}
	total := 0
	for t := 0; t <= s.n; t++ {
		total += ringChoose((s.n+t)/2, t)
		s.last[t] = uint16(total - 1)
	}
	// Layer 8 starts at zero. Layers 8 and 9 fit without wrapping in
	// either ring, so the switch at layer 10 needs no moves.
	origin := 0
	if s.n >= 8 {
		origin = int(s.last[7]) + 1
	}
	for t := 0; t <= s.n; t++ {
		w := ringWidth(t)
		pos := int(s.last[t]) - origin
		// At most two wraps. Avoid variable division on small ARM targets.
		for pos < 0 {
			pos += w
		}
		for pos >= w {
			pos -= w
		}
		s.last[t] = uint16(pos)
	}
}

func (s *ringSolver) fill() {
	s.buf[s.last[0]] = uint16(1 + (s.n/2)*s.price)
	for t := 1; t <= s.n; t++ {
		m := (s.n + t) / 2
		rank := ringChoose(m, t) - 1
		for mask := uint16(1<<t-1) << (m - t); mask != 0; mask = ringNext(mask, m, t) {
			score, pick := s.best(mask, t) // all reads precede the possibly aliasing write
			s.buf[s.slot(t, rank)] = uint16(score)
			if t == traceLayer {
				w := &s.buf[traceBase+rank/4]
				shift := 4 * (rank % 4)
				*w = *w&^(15<<shift) | uint16(pick)<<shift
			}
			rank--
		}
	}
}

// SolveRing has the same contract and tie order as Solve. It evaluates
// every structurally reachable subset, keeping scores and choices in
// 833 words. At most nine remaining groups are solved a second time.
func SolveRing(c *Costs, n, price int) (Result, bool) {
	var r Result
	if c == nil || n < 1 || n > MaxGroups || price < 0 || price > MinGroups {
		return r, false
	}
	for i := range n {
		if c[i][i] == 0 || c[i][i] > 256 {
			return r, false
		}
	}
	s := ringSolver{c: c, price: price}
	for active := uint16(1<<n - 1); active != 0; {
		s.prepare(active)
		s.fill()
		// Above layer 10 all children survive. The stored nibble takes
		// us across layer 10. In the smaller solve all layers survive.
		for mask := uint16(1<<s.n - 1); mask != 0; {
			t := bits.OnesCount16(mask)
			if s.n >= traceLayer && t < traceLayer {
				break
			}
			i, j := bits.Len16(mask)-1, 0
			if t == traceLayer {
				rank := ringRank(mask, (s.n+t)/2, t)
				j = int(s.buf[traceBase+rank/4]>>(4*(rank%4))) & 15
			} else {
				_, j = s.best(mask, t)
			}
			a, b := s.id[i], s.id[j]
			r.Groups[r.Count] = Group{a, b}
			r.Count++
			r.Entries += int(c[a][b])
			active &^= 1<<a | 1<<b
			mask &^= 1<<i | 1<<j
		}
	}
	return r, true
}
