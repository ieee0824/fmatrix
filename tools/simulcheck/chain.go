package main

// A tile consists of 128 three-row products and 34 extra rows. In each
// of two chains 17 inner checks handle three products each. The two
// chains jointly check the remaining 26 products. See docs/CARRY_CHAIN.md.
const (
	chainLen    = 17
	chainExtra  = 26
	chainInner  = 3 * chainLen * 2
	chainTile   = chainInner + chainExtra
	chainChecks = 2 * chainLen
)

type chainRows struct {
	h                                            int
	weight                                       []int
	coeff                                        [chainLen][chainExtra]int
	left, product, verify, previous, outerMatrix []float32
}

type chainStats struct {
	columns, outer, inner, changed, dots int
}

// One column is 9^i in balanced base 29, modulo 29^17. No wide integer
// arithmetic is needed to generate the digits.
func (p *chainRows) coefficients() {
	p.coeff[0][0] = 1
	for j := 1; j < chainLen; j++ {
		p.coeff[j][0] = 0
	}
	for i := 1; i < chainExtra; i++ {
		carry := 0
		for j := range chainLen {
			x := 9*p.coeff[j][i-1] + carry
			p.coeff[j][i] = centeredOdd(x, 29)
			carry = (x - p.coeff[j][i]) / 29
		}
	}
}

func chainBase(i int) int {
	if i < chainInner && i%3 == 1 {
		return 121
	}
	return 127
}

func chainLinear(i, x, y, z int) int {
	switch i {
	case 0:
		return 7*x - 2*y
	case 1:
		return 6*x - 3*y - 3*z
	default:
		return -48*x + 465*y + 6*z
	}
}

// All dimensions in this fixed-capacity experiment are exact tiles.
// The source and output are split into three consecutive planes.
func (p *chainRows) pack(r *rowData) {
	if r.k < 1 || r.k > 1024 || r.n <= 0 || r.m <= 0 || r.m%(3*chainTile) != 0 || 3*p.h != r.m {
		panic("chain shape")
	}
	p.coefficients()
	h := p.h
	clear(p.weight)
	for i := range r.m {
		w := 0
		for _, v := range r.a[i*r.k:][:r.k] {
			w += int(v & 1)
		}
		p.weight[i] = w
	}
	for base := 0; base < h; base += chainTile {
		start := h + (base/chainTile)*chainChecks
		for k := range r.k {
			var inner [chainChecks]int
			for i := range chainTile {
				off := (base+i)*r.k + k
				x, y, z := int(r.a[off]), int(r.a[off+h*r.k]), int(r.a[off+2*h*r.k])
				b := chainBase(i)
				p.left[off] = float32(x + b*(y+b*z))
				if i < chainInner {
					inner[i/3] += chainLinear(i%3, x, y, z)
				}
			}
			for j := range chainChecks {
				value := 29 * inner[j]
				if j%chainLen != 0 {
					value -= inner[j-1]
				}
				// First chain sees h, second sees y. The difference of a
				// provisional and a true middle digit depends on BOTH carries.
				plane := 2 - j/chainLen
				off := (base+chainInner+plane*h)*r.k + k
				for i, v := range p.coeff[j%chainLen] {
					value += v * int(r.a[off+i*r.k])
				}
				p.left[(start+j)*r.k+k] = float32(value)
			}
		}
	}
}

// Decoder for one column. Dots use source rows only when a nonzero
// carry is ambiguous or an extreme aggregate needs its sign determined.
type chainColumn struct {
	p            *chainRows
	r            *rowData
	dst          []float32
	stats        *chainStats
	base, col, j int
}

func (s *chainColumn) digit(i, plane int) int {
	return int(s.dst[(s.base+i+plane*s.p.h)*s.r.n+s.col])
}
func (s *chainColumn) exact(i int, upper bool) int {
	row := s.base + i
	if upper {
		row += 2 * s.p.h
	}
	s.stats.dots++
	x := 0
	for k, a := range s.r.a[row*s.r.k:][:s.r.k] {
		x += int(a) * int(s.r.b[s.j][k*s.r.n+s.col])
	}
	if upper {
		return s.digit(i, 2) - x
	}
	return (x - s.digit(i, 0)) / chainBase(i)
}
func (s *chainColumn) read(i, v int, upper bool) int {
	v = centeredOdd(v, 9)
	b := chainBase(i)
	bound := s.p.weight[s.base+i] + oddAbs(s.digit(i, 0))
	if upper {
		bound = s.p.weight[s.base+i+s.p.h] + oddAbs(s.digit(i, 1)) + 8
	}
	if oddAbs(v)+bound/b < 9 {
		return v
	}
	return s.exact(i, upper)
}
func (s *chainColumn) fix(i, a, c int) {
	if a == 0 && c == 0 {
		return
	}
	s.stats.changed++
	b := chainBase(i)
	at := (s.base+i)*s.r.n + s.col
	step := s.p.h * s.r.n
	s.dst[at] += float32(b * a)
	s.dst[at+step] += float32(b*c - a)
	s.dst[at+2*step] -= float32(c)
}

// d=891a0-254c0+729a1-360c1-6561a2+59049c2.
// Solve from low to high powers of nine. A zero residue of c1 can be
// ±9; read checks the bound even in that case.
func (s *chainColumn) recoverInner(i, d int) {
	if d == 0 {
		return
	}
	s.stats.inner++
	c0 := s.read(i, 4*d, true)
	d = (d + 254*c0) / 9
	c1 := s.read(i+1, 2*d, true)
	d = (d + 40*c1) / 9
	a0 := s.read(i, 5*d, false)
	d = (d - 11*a0) / 9
	a1 := s.read(i+1, d, false)
	d = (d - a1) / 9
	a2 := s.read(i+2, -d, false)
	c2 := (d + a2) / 9
	s.fix(i, a0, c0)
	s.fix(i+1, a1, c1)
	s.fix(i+2, a2, c2)
}

// 29^17 = chainUnit * chainHigh. Split the integer between base-29
// digits 7 and 8. The low part may become signed during division.
const (
	chainUnit int64 = 500246412961
	chainHigh int64 = 14507145975869
	chainTHi  int64 = 12915798538130 // 9^26 / 29^8
	chainTLo  int64 = 213214229311   // 9^26 % 29^8
)

type chainSum struct{ hi, lo int64 }

// Return -sum(29^j*d[j]) mod 29^17. Apply the high remainder at each
// step so even the largest discrepancy fits on a 32-bit target with int64.
func chainResidue(d *[chainLen]int) chainSum {
	var value chainSum
	for j := chainLen - 1; j >= 8; j-- {
		value.hi = (29*value.hi - int64(d[j])) % chainHigh
	}
	for j := 7; j >= 0; j-- {
		value.lo = 29*value.lo - int64(d[j])
	}
	value.hi += value.lo / chainUnit
	value.lo %= chainUnit
	if value.lo < 0 {
		value.lo += chainUnit
		value.hi--
	}
	value.hi %= chainHigh
	if value.hi < 0 {
		value.hi += chainHigh
	}
	return value
}

func (s *chainColumn) recoverExtra(d *[chainLen]int, upper bool) (result [chainExtra]int) {
	sum := chainResidue(d)
	if sum == (chainSum{}) {
		return
	}
	s.stats.outer++
	// A sum in [-T+1,T-1] has at most two representatives. If both
	// fit, each has magnitude > 9^25-1, so digit 25 selects the sign.
	pos := sum.hi < chainTHi || sum.hi == chainTHi && sum.lo < chainTLo
	neg := sum.hi > chainHigh-chainTHi-1 || sum.hi == chainHigh-chainTHi-1 && sum.lo > chainUnit-chainTLo
	known := pos && neg
	if known {
		result[chainExtra-1] = s.exact(chainTile-1, upper)
	}
	if !pos || result[chainExtra-1] < 0 {
		sum.hi -= chainHigh
	}
	for i := range chainExtra {
		if sum == (chainSum{}) {
			break
		}
		part := sum.lo + (sum.hi%9)*chainUnit
		if !known || i < chainExtra-1 {
			result[i] = s.read(chainInner+i, int(part%9), upper)
		}
		sum = chainSum{sum.hi / 9, (part - int64(result[i])) / 9}
	}
	if sum != (chainSum{}) {
		panic("chain residual")
	}
	return
}

// Check if the extra digits are all zero. On success the same recurrence
// directly returns the inner discrepancies. Calls after subtracting the
// extra digits must always succeed.
func chainPeel(d *[chainLen]int, out *[chainLen]int) bool {
	prev := 0
	for i, x := range d {
		x += prev
		if x%29 != 0 {
			return false
		}
		prev = x / 29
		out[i] = prev
	}
	return true
}

func (s *chainColumn) repair(d *[2][chainLen]int) {
	s.stats.columns++
	var inner [2][chainLen]int
	if !chainPeel(&d[0], &inner[0]) || !chainPeel(&d[1], &inner[1]) {
		c := s.recoverExtra(&d[0], true)
		for i, v := range c {
			if v != 0 {
				for j := range chainLen {
					q := s.p.coeff[j][i] * v
					d[0][j] += q
					d[1][j] -= 127 * q
				}
			}
		}
		a := s.recoverExtra(&d[1], false)
		for i, v := range a {
			if v != 0 {
				for j := range chainLen {
					d[1][j] += s.p.coeff[j][i] * v
				}
			}
			s.fix(chainInner+i, v, c[i])
		}
		if !chainPeel(&d[0], &inner[0]) || !chainPeel(&d[1], &inner[1]) {
			panic("chain checks")
		}
	}
	for side, row := range inner {
		for j, v := range row {
			s.recoverInner(3*(side*chainLen+j), v)
		}
	}
}
