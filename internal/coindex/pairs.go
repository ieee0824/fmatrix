// Package coindex selects disjoint pairs of at most 16 dictionaries.
// A pair consumes one lookup and a single dictionary of its own.
// Costs count only active entries and a fixed price per lookup.
package coindex

import "math/bits"

const (
	MaxGroups = 16
	// Larger than the largest possible active-table sum, 16*256.
	MinGroups = 4097
	Slots     = 2584 // F(18)
)

// Costs is upper triangular. A diagonal is the single dictionary size,
// an edge its joint size. A zero edge or one larger than 256 is forbidden.
type Costs [MaxGroups][MaxGroups]uint16

type Group struct{ A, B uint8 }

// Result lists singletons (A==B) and pairs in increasing A order.
type Result struct {
	Groups         [MaxGroups]Group
	Count, Entries int
}

type solver struct {
	comb     [MaxGroups + 1][MaxGroups + 1]uint16
	start    [MaxGroups + 1]uint16
	value    [Slots]uint16
	n, price int
	c        *Costs
}

func (s *solver) prepare() int {
	total := 0
	for t := 0; t <= s.n; t++ {
		s.comb[t][0], s.comb[t][t] = 1, 1
		for j := 1; j < t; j++ {
			s.comb[t][j] = s.comb[t-1][j-1] + s.comb[t-1][j]
		}
	}
	for t := 0; t <= s.n; t++ {
		s.start[t] = uint16(total)
		total += int(s.comb[(s.n+t)/2][t])
	}
	s.value[0] = uint16(1 + (s.n/2)*s.price)
	return total
}

// Every cleared bit above the least remaining bit needed a distinct
// lower partner. A t-set therefore lies in the last floor((n+t)/2)
// positions. Colex rank restricted to this suffix is a dense index.
func (s *solver) rank(mask uint16) int {
	t := bits.OnesCount16(mask)
	z := mask >> ((s.n - t + 1) / 2)
	k := s.start[t]
	for i := 1; z != 0; i++ {
		k += s.comb[bits.TrailingZeros16(z)][i]
		z &= z - 1
	}
	return int(k)
}

// Shift the score by floor(n/2)*price+1, so no reachable result
// equals zero and all scores fit in uint16, even for MinGroups.
// A singleton costs q_i and a pair costs q_ij-price.
func (s *solver) score(mask uint16) int {
	k := s.rank(mask)
	if v := s.value[k]; v != 0 {
		return int(v)
	}
	cost, _ := s.best(mask)
	s.value[k] = uint16(cost)
	return cost
}

func (s *solver) best(mask uint16) (int, int) {
	i := bits.TrailingZeros16(mask)
	rest := mask & (mask - 1)
	x, j := s.score(rest)+int(s.c[i][i]), i
	for a := rest; a != 0; a &= a - 1 {
		b := bits.TrailingZeros16(a)
		q := int(s.c[i][b])
		if q > 0 && q <= 256 {
			if y := s.score(rest&^(1<<b)) + q - s.price; y < x {
				x, j = y, b
			}
		}
	}
	return x, j
}

// Solve minimizes Entries + price*Count. MinGroups gives the smallest
// number of groups, breaking ties by Entries. At equal cost choose the
// singleton first, then the smallest possible second index.
func Solve(c *Costs, n, price int) (Result, bool) {
	var r Result
	if c == nil || n < 1 || n > MaxGroups || price < 0 || price > MinGroups {
		return r, false
	}
	for i := range n {
		if c[i][i] == 0 || c[i][i] > 256 {
			return r, false
		}
	}
	s := solver{c: c, n: n, price: price}
	s.prepare()
	for mask := uint16(1)<<n - 1; mask != 0; {
		i := bits.TrailingZeros16(mask)
		_, j := s.best(mask)
		r.Groups[r.Count] = Group{uint8(i), uint8(j)}
		r.Count++
		r.Entries += int(c[i][j])
		mask &^= 1<<i | 1<<j
	}
	return r, true
}
