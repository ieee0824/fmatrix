//go:build !armprobe || holesprobe

package indexpanel

import "math/bits"

// Holes describes each row by two small disjoint subsets of the
// unselected columns. Both eight-byte and six-byte right tables use
// the same indices. recipes holds the exact list of table entries.
type Holes struct {
	m, k, stride, second int
	active, data         []byte
	recipes              []uint16
	six                  bool
}

const noPoint = 31

func holeKey(x, y, z int) uint16 { return uint16(x<<10 | y<<5 | z) }

func locality10(x int) int {
	if x < 4 {
		return 0
	}
	return 1 + (x-4)/3
}

func cycle10(x int) int {
	if x == 3 {
		return 0
	}
	if x == 6 || x == 9 {
		return x - 2
	}
	return x + 1
}

// The two windows see even and odd triples respectively. Within an
// opposite colour they have the edges of three cliques (4,3,3).
func window21(x, y, z int) int {
	if z != noPoint {
		if x%2 == y%2 && x%2 == z%2 {
			return 1 << uint(x%2)
		}
		return 0
	}
	i, j := x/2, y/2
	if x%2 == y%2 {
		if locality10(i) == locality10(j) {
			return 3
		}
		return 1 << uint(x%2)
	}
	if x%2 == 1 {
		i, j = j, i
	}
	if j == i || j == cycle10(i) {
		return 0
	}
	if j == (i+4)%10 {
		return 2
	}
	if j == (i+6)%10 {
		return 1
	}
	return 3
}

func holeColor(x int) int {
	if x < 3 {
		return 0
	}
	if x < 7 {
		return 1
	}
	return (x - 1) / 3
}

func triple22(x, y, z int) bool {
	a, b, c := holeColor(x), holeColor(y), holeColor(z)
	if a == b || b == c {
		return true
	}
	switch a*100 + b*10 + c {
	case 345, 245, 15, 14, 123, 23, 45, 26, 46, 246, 136, 156, 356:
		return true
	}
	return false
}

// The temporary inverse map is discarded on completion. Code zero is
// unused, so a zero-initialized map also marks all missing subsets.
type holeCodes struct{ index [1 << 15]uint16 }

func (p *Holes) enumerate(n int, plain bool, c *holeCodes) {
	p.stride = 2
	if n == 22 || n == 21 && plain {
		p.stride = 3
	}
	limit := 20
	if n == 22 {
		limit = 22
	}
	var counts [4]int
	visit := func(f func(key uint16, side int)) {
		if n <= 21 {
			for y := 1; y < 20; y++ {
				for x := 0; x < y; x++ {
					side := 3
					if !plain {
						if n == 20 && (y == x+1 || y-x == 19) {
							continue
						}
						if n == 21 {
							side = window21(x, y, noPoint)
						}
					}
					if side != 0 {
						f(holeKey(x, y, noPoint), side)
					}
				}
			}
		}
		if n >= 21 {
			for z := 2; z < limit; z++ {
				for y := 1; y < z; y++ {
					for x := 0; x < y; x++ {
						side := 3
						if !plain {
							if n == 21 {
								side = window21(x, y, z)
							}
							if n == 22 && !triple22(x, y, z) {
								continue
							}
						}
						if side != 0 {
							f(holeKey(x, y, z), side)
						}
					}
				}
			}
		}
	}
	visit(func(_ uint16, side int) { counts[side]++ })
	// Left-only, shared, right-only. In the 21-column cover these
	// contain 163,84,163 records, hence two windows of 247 each.
	p.second = counts[1]
	p.recipes = make([]uint16, counts[1]+counts[2]+counts[3])
	next := [4]int{0, 0, counts[1] + counts[3], counts[1]}
	visit(func(key uint16, side int) {
		id := next[side]
		next[side]++
		p.recipes[id] = key
		if c != nil {
			c.index[key] = uint16(id + 1)
		}
	})
}

func triangle(x, y int) int    { return y*(y-1)/2 + x }
func tripleID(x, y, z int) int { return z*(z-1)*(z-2)/6 + triangle(x, y) }
func diagonalID(x, y int) int {
	v := triangle(x, y-1)
	if y == 19 {
		v--
	}
	return v
}

func (p *Holes) indices(h *[6]int, c *holeCodes, n int, plain bool) (int, int) {
	if plain {
		if n == 22 {
			return tripleID(h[0], h[1], h[2]), tripleID(h[3], h[4], h[5])
		}
		first := triangle(h[0], h[1])
		if n == 20 || h[4] == 20 {
			return first, triangle(h[2], h[3])
		}
		return first, 190 + tripleID(h[2], h[3], h[4])
	}
	if n == 20 {
		// Opposite points in cyclic order can never be neighbours.
		return diagonalID(h[0], h[2]), diagonalID(h[1], h[3])
	}
	if n == 21 {
		end := 5
		if h[4] == 20 {
			end = 4
		}
		for i := 0; i < end; i++ {
			for j := i + 1; j < end; j++ {
				a := int(c.index[holeKey(h[i], h[j], noPoint)]) - 1
				if a < 0 {
					continue
				}
				rest := [3]int{noPoint, noPoint, noPoint}
				k := 0
				for t := range end {
					if t != i && t != j {
						rest[k] = h[t]
						k++
					}
				}
				b := int(c.index[holeKey(rest[0], rest[1], rest[2])]) - 1
				if b < 0 {
					continue
				}
				if a > b {
					a, b = b, a
				}
				if a < 247 && b >= p.second {
					return a, b
				}
			}
		}
	} else {
		for j := 1; j < 5; j++ {
			for k := j + 1; k < 6; k++ {
				a := int(c.index[holeKey(h[0], h[j], h[k])]) - 1
				if a < 0 {
					continue
				}
				var rest [3]int
				u := 0
				for t := 1; t < 6; t++ {
					if t != j && t != k {
						rest[u] = h[t]
						u++
					}
				}
				b := int(c.index[holeKey(rest[0], rest[1], rest[2])]) - 1
				if b >= 0 {
					return min(a, b), max(a, b)
				}
			}
		}
	}
	panic("incomplete hole cover")
}

// PackHoles handles 16 selections among 20, 21 or 22 active columns,
// scattered anywhere in up to 256 original columns. Plain keeps all
// candidate pairs and/or triples as a matched control.
func PackHoles(cols []byte, m, k int, plain bool) (*Holes, error) {
	active, index, err := activeMap(cols, m, k, 16, 22)
	n := len(active)
	if err != nil || n < 20 {
		return nil, ErrShape
	}
	p := &Holes{m: m, k: k, active: active}
	var codes *holeCodes
	if n > 20 && !plain {
		codes = new(holeCodes)
	}
	p.enumerate(n, plain, codes)
	p.data = make([]byte, p.stride*m)
	for i := range m {
		mask := uint32(1)<<n - 1
		for _, x := range cols[16*i : 16*i+16] {
			mask &^= 1 << index[x]
		}
		var h [6]int
		for j := 0; mask != 0; j++ {
			h[j] = bits.TrailingZeros32(mask)
			mask &= mask - 1
		}
		a, b := p.indices(&h, codes, n, plain)
		// In the six-byte scan the first load may use the next two
		// bytes and the second may use the preceding two, even at ends.
		if a < 0 || a >= b || b >= len(p.recipes) || b < p.second {
			panic("invalid ordered pair")
		}
		if p.stride == 2 {
			if a > 255 || b-p.second > 255 {
				panic("invalid byte window")
			}
			p.data[2*i] = byte(a)
			p.data[2*i+1] = byte(b - p.second)
		} else {
			v := a | (b << 12)
			p.data[3*i] = byte(v)
			p.data[3*i+1] = byte(v >> 8)
			p.data[3*i+2] = byte(v >> 16)
		}
	}
	return p, nil
}

func (p *Holes) Digits() *Holes { q := *p; q.six = true; return &q }
func (p *Holes) Bytes() int     { return len(p.active) + len(p.data) + 2*len(p.recipes) }
func (p *Holes) WorkLen4() int {
	if p.six {
		return 3 * (len(p.recipes) / 2)
	}
	return 2 * len(p.recipes)
}
