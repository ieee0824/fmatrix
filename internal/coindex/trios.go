package coindex

import "math/bits"

// TripleCosts holds the observed dictionary cardinalities, indexed
// by colex rank. Every multi-group slot is optional. Zero or >256
// forbids a group. Indices passed to Pair / Triple are strictly increasing.
type TripleCosts struct {
	Single  [16]uint16
	pairs   [120]uint16
	triples [560]uint16
}

func (c *TripleCosts) Pair(i, j int) *uint16 {
	return &c.pairs[j*(j-1)/2+i]
}

func (c *TripleCosts) Triple(i, j, k int) *uint16 {
	return &c.triples[k*(k-1)*(k-2)/6+j*(j-1)/2+i]
}

type Objective uint8

const (
	Lookups Objective = iota
	Operations
	Storage
)

type Part struct {
	ID   [3]uint8
	Size uint8
}

type Partition struct {
	Parts [MaxGroups]Part
	Count int
}

const (
	tripleSlots = 7739
	// At most 13 operations per source byte of a key, with at
	// most 256 active keys per part. Larger prices force the
	// smallest number of lookups and need no additional range.
	maxCharge = 13*MaxGroups*256 + 1
)

type tripleSolver struct {
	values [tripleSlots]uint32
	starts [MaxGroups + 1]uint16
	offset [MaxGroups + 1]uint8
	per    [4]int
	price  int
	cap    int
	c      *TripleCosts
}

func (s *tripleSolver) prepare(n, limit, rows int, mode Objective) int {
	s.cap = limit
	s.price = maxCharge
	s.per = [4]int{0, 13, 25, 37}
	switch mode {
	case Operations:
		if rows <= maxCharge/6 {
			s.price = 6 * rows
		}
	case Storage:
		s.price = min(maxCharge, min(rows, maxCharge)+4)
		s.per = [4]int{0, 9, 10, 11}
	}
	total := 0
	for t := 0; t <= n; t++ {
		s.starts[t] = uint16(total)
		d := (n - t + limit - 1) / limit
		s.offset[t] = uint8(d)
		total += ringChoose(n-d, t)
	}
	s.values[0] = 1
	return total
}

func (s *tripleSolver) rank(mask uint16) int {
	t := bits.OnesCount16(mask)
	p := int(s.starts[t])
	z := mask >> s.offset[t]
	for j := 1; z != 0; j++ {
		p += ringChoose(bits.TrailingZeros16(z), j)
		z &= z - 1
	}
	return p
}

func (s *tripleSolver) score(mask uint16) int {
	r := s.rank(mask)
	if x := s.values[r]; x != 0 {
		return int(x)
	}
	cost, _ := s.best(mask)
	s.values[r] = uint32(cost)
	return cost
}

func (s *tripleSolver) best(mask uint16) (int, Part) {
	i := bits.TrailingZeros16(mask)
	rest := mask & (mask - 1)
	part := Part{ID: [3]uint8{uint8(i)}, Size: 1}
	cost := s.score(rest) + s.per[1]*int(s.c.Single[i])
	if s.cap >= 2 {
		for y := rest; y != 0; y &= y - 1 {
			j := bits.TrailingZeros16(y)
			q := int(*s.c.Pair(i, j))
			if q > 0 && q <= 256 {
				if x := s.score(rest&^(1<<j)) + s.per[2]*q; x < cost {
					cost = x
					part = Part{ID: [3]uint8{uint8(i), uint8(j)}, Size: 2}
				}
			}
		}
	}
	if s.cap >= 3 {
		for y := rest; y != 0; y &= y - 1 {
			j := bits.TrailingZeros16(y)
			for z := y & (y - 1); z != 0; z &= z - 1 {
				k := bits.TrailingZeros16(z)
				q := int(*s.c.Triple(i, j, k))
				if q > 0 && q <= 256 {
					if x := s.score(rest&^(1<<j|1<<k)) + s.per[3]*q; x < cost {
						cost = x
						part = Part{ID: [3]uint8{uint8(i), uint8(j), uint8(k)}, Size: 3}
					}
				}
			}
		}
	}
	return cost + s.price, part
}

// SolveTriples selects a disjoint cover. For parts of size r with q
// distinct words it minimizes the sum of (12r+1)q+6*rows (Operations)
// or (8+r)q+4+rows (Storage). Lookups first minimizes the number of
// tables, then total (12r+1)q. Ties: smaller part containing the first
// remaining group, then lexicographic by the other group IDs.
func SolveTriples(c *TripleCosts, n, limit, rows int, mode Objective) (Partition, bool) {
	var r Partition
	if c == nil || n < 1 || n > MaxGroups || limit < 1 || limit > 3 || rows < 1 || mode > Storage {
		return r, false
	}
	for i := range n {
		if c.Single[i] == 0 || c.Single[i] > 256 {
			return r, false
		}
	}
	s := tripleSolver{c: c}
	s.prepare(n, limit, rows, mode)
	for mask := uint16(1)<<n - 1; mask != 0; {
		_, g := s.best(mask)
		r.Parts[r.Count] = g
		r.Count++
		for _, i := range g.ID[:g.Size] {
			mask &^= 1 << i
		}
	}
	return r, true
}
