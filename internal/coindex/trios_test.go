package coindex

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestTripleRanks(t *testing.T) {
	pairs, triples := 0, 0
	var c TripleCosts
	for k := range 16 {
		for j := range k {
			if c.Pair(j, k) != &c.pairs[pairs] {
				t.Fatal("pair rank", j, k)
			}
			pairs++
			for i := range j {
				if c.Triple(i, j, k) != &c.triples[triples] {
					t.Fatal("triple rank", i, j, k)
				}
				triples++
			}
		}
	}
	for n := 1; n <= 16; n++ {
		for limit := 1; limit <= 3; limit++ {
			s := tripleSolver{}
			count := s.prepare(n, limit, 8, Operations)
			owner := make([]bool, count)
			seen := make([]bool, 1<<n)
			arcs := 0
			var visit func(uint16)
			visit = func(mask uint16) {
				if seen[mask] {
					return
				}
				seen[mask] = true
				r := s.rank(mask)
				if r >= count || owner[r] {
					t.Fatal("rank", mask, r, count)
				}
				owner[r] = true
				if mask == 0 {
					return
				}
				next := mask & (mask - 1)
				visit(next)
				arcs++
				if limit < 2 {
					return
				}
				for y := next; y != 0; y &= y - 1 {
					j := y & -y
					visit(next ^ j)
					arcs++
					if limit < 3 {
						continue
					}
					for z := y ^ j; z != 0; z &= z - 1 {
						visit(next ^ j ^ (z & -z))
						arcs++
					}
				}
			}
			visit(uint16(1)<<n - 1)
			for j, taken := range owner {
				if !taken {
					t.Fatal("unused", n, limit, j)
				}
			}
			if n == 16 && limit == 3 && (arcs != 211701 || count != tripleSlots) {
				t.Fatal(arcs, count)
			}
		}
	}
}

// Independent whole-partition enumeration on small instances.
func bruteTriples(c *TripleCosts, n, limit, rows int, mode Objective) Partition {
	var best, now Partition
	var low int64
	var walk func(uint16, int64)
	walk = func(mask uint16, cost int64) {
		if mask == 0 {
			if low == 0 || cost < low {
				low = cost
				best = now
			}
			return
		}
		a := bits.TrailingZeros16(mask)
		for count := 1; count <= limit; count++ {
			for j := a; j < n; j++ {
				if (count == 1) != (j == a) || mask>>j&1 == 0 {
					continue
				}
				for k := j; k < n; k++ {
					if (count == 3) != (k > j) || mask>>k&1 == 0 {
						continue
					}
					g := Part{ID: [3]uint8{uint8(a)}, Size: uint8(count)}
					q := c.Single[a]
					if count > 1 {
						g.ID[1] = uint8(j)
						q = *c.Pair(a, j)
					}
					if count > 2 {
						g.ID[2] = uint8(k)
						q = *c.Triple(a, j, k)
					}
					if q == 0 || q > 256 {
						continue
					}
					charge := int64(q) * int64(12*count+1)
					switch mode {
					case Operations:
						charge += 6 * int64(rows)
					case Lookups:
						charge += 1 << 32
					case Storage:
						charge = int64(rows) + 4 + int64(8+count)*int64(q)
					}
					now.Parts[now.Count] = g
					now.Count++
					walk(mask&^(1<<a|1<<j|1<<k), cost+charge)
					now.Count--
					now.Parts[now.Count] = Part{}
				}
			}
		}
	}
	walk(uint16(1)<<n-1, 0)
	return best
}

func TestTripleSearch(t *testing.T) {
	rng := rand.New(rand.NewPCG(238, 1))
	var c TripleCosts
	for n := 1; n <= 8; n++ {
		for rep := range 4 {
			for i := range n {
				c.Single[i] = uint16(1 + rng.IntN(256))
			}
			for _, a := range [][]uint16{c.pairs[:], c.triples[:]} {
				for i := range a {
					a[i] = uint16(rng.IntN(333))
					if rep == 0 {
						a[i] = 256
					}
				}
			}
			for _, m := range []int{1, 257, 8874, 8875, 1 << 30} {
				for cap := 1; cap <= 3; cap++ {
					for obj := Lookups; obj <= Storage; obj++ {
						want := bruteTriples(&c, n, cap, m, obj)
						if got, ok := SolveTriples(&c, n, cap, m, obj); !ok || want != got {
							t.Fatal(n, m, cap, obj, want, got)
						}
					}
				}
			}
		}
	}
	for i := range 16 {
		c.Single[i] = 256
	}
	for i := range c.pairs {
		c.pairs[i] = 256
	}
	for i := range c.triples {
		c.triples[i] = 256
	}
	for obj := Lookups; obj <= Storage; obj++ {
		if p, ok := SolveTriples(&c, 16, 3, 1<<30, obj); !ok || p.Count != 6 {
			t.Fatal(p, ok)
		}
	}
	for _, u := range [][4]int{{1, 1, 0, 0}, {17, 1, 1, 0}, {1, 0, 1, 0}, {1, 4, 1, 0}, {1, 1, 1, 3}} {
		if _, ok := SolveTriples(&c, u[0], u[1], u[2], Objective(u[3])); ok {
			t.Fatal(u)
		}
	}
	c.Single[1] = 0
	if _, ok := SolveTriples(&c, 2, 2, 2, Lookups); ok {
		t.Fatal("zero singleton")
	}
	if _, ok := SolveTriples(nil, 2, 2, 2, Lookups); ok {
		t.Fatal("nil")
	}
}
