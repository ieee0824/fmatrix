package productgrid

import (
	"math/bits"
	"unsafe"
)

// Flexible allows a separate diagonal value >=2 for each symbol on
// axes of width >=3. Their joint kernel must divide the input entrywise.
// Widths 2 may have any positive rational kernel of positive determinant.
// Boundary scales may be nonzero rationals. Input entries remain integers.
type Flexible struct {
	streams    [][]byte
	rows, cols []slot
	mid        []uint64
	dual       [][]edge
	wide       [][]uint64
}
type edge struct{ a, b uint64 }

// CompileFlexible discovers the labels from maximum ratios. It stores
// integral two-input transforms. No divisions are needed at application.
// With h binary axes it uses O(n(1+h)) retained words, O(n) scratch
// during compilation and O(n²) fixed-width word operations.
func CompileFlexible(a []int64, n int) (*Flexible, error) {
	if n < 2 || len(a)/n != n || len(a)%n != 0 {
		return nil, ErrShape
	}
	s := peaks(a, n)
	if s == nil {
		return nil, ErrGrid
	}
	p := s.flexible()
	if p == nil {
		return nil, ErrGrid
	}
	return p, nil
}

func (s *labels) binaryFirst() int {
	b := 1
	for _, w := range s.widths {
		if w == 2 {
			b *= 2
		}
	}
	r, c := make([]int, s.n), make([]int, s.n)
	for i := range s.row {
		v, k, u, t := i, 0, 1, b
		for _, w := range s.widths {
			if w == 2 {
				k += u * (v % w)
				u *= w
			} else {
				k += t * (v % w)
				t *= w
			}
			v /= w
		}
		r[k], c[k] = s.row[i], s.col[i]
	}
	s.row, s.col = r, c
	return b
}

func (s *labels) quotient(i, j int, d uint64) uint64 {
	a, b := s.cross(i, j, d)
	if a == 0 || b > limit/a {
		return 0
	}
	return a * b
}

// Cancel terms on opposite sides before forming a product.
func fraction(a, b, c, d uint64) uint64 {
	for _, v := range [2]uint64{c, d} {
		g := gcd(a, v)
		a /= g
		v /= g
		if b%v != 0 {
			return 0
		}
		b /= v
	}
	if b > limit/a {
		return 0
	}
	return a * b
}
func equalFour(x, y [4]uint64) bool {
	for _, a := range x {
		for j, b := range y {
			g := gcd(a, b)
			a /= g
			y[j] /= g
		}
		if a != 1 {
			return false
		}
	}
	return y == [4]uint64{1, 1, 1, 1}
}
func sameRatio(a, b, c, d uint64) bool {
	h, l := bits.Mul64(a, d)
	u, v := bits.Mul64(b, c)
	return h == u && l == v
}

// Append one row bit at a time. D initially holds row zero. D[p,q,v]
// is the gcd across input prefixes whose remaining digits are q,v,
// for the row with prefix p and all remaining row digits zero.
func (s *labels) binaryStage(d []uint64, bit int, layer []edge) bool {
	a0, b0 := mag(s.at(0, 0)), mag(s.at(0, bit))
	ai, bi := mag(s.at(bit, 0)), mag(s.at(bit, bit))
	if !less(ai, a0, bi, b0) {
		return false
	}
	for i := range bit {
		x := i + bit
		a, b := mag(s.at(x, 0)), mag(s.at(x, bit))
		c, f := mag(s.at(i, 0)), mag(s.at(i, bit))
		if !equalFour([4]uint64{b, c, ai, b0}, [4]uint64{a, f, bi, a0}) {
			return false
		}
		l, r := ratio{a, c}, ratio{b, f}
		l.reduce()
		r.reduce()
		for j := range s.n {
			m := l
			if j&bit != 0 {
				m = r
			}
			if !sameRatio(mag(s.at(x, j)), mag(s.at(i, j)), m.p, m.q) {
				return false
			}
		}
		for j := i; j < s.n; j += bit * 2 {
			u, v := d[j], d[j+bit]
			if u%l.q != 0 || v%r.q != 0 || u/l.q > limit/l.p || v/r.q > limit/r.p {
				return false
			}
			w, z := u/l.q*l.p, v/r.q*r.p
			g, h := gcd(u, v), gcd(w, z)
			layer[j], layer[j+bit] = edge{u / g, v / g}, edge{w / h, z / h}
			d[j], d[j+bit] = g, h
		}
	}
	return true
}

func (s *labels) flexible() *Flexible {
	n := s.n
	B := s.binaryFirst()
	p := &Flexible{rows: make([]slot, n), cols: make([]slot, n), mid: make([]uint64, n)}
	d := make([]uint64, n)
	for j := range n {
		v := s.at(0, j)
		p.cols[j] = slot{s.col[j], signedScale(1, v < 0)}
		d[j] = mag(v)
	}
	for bit := 1; bit < B; bit *= 2 {
		layer := make([]edge, n)
		if !s.binaryStage(d, bit, layer) {
			return nil
		}
		p.dual = append(p.dual, layer)
	}
	scale := uint64(1)
	step := B
	for _, w := range s.widths {
		if w == 2 {
			continue
		}
		t := make([]uint64, w)
		t[0] = s.quotient(step, 2*step, 1)
		if t[0] < 2 {
			return nil
		}
		peak := t[0]
		for j := 1; j < w; j++ {
			t[j] = s.quotient(j*step, j*step, t[0])
			if t[j] < 2 {
				return nil
			}
			peak = max(peak, t[j])
		}
		if peak > limit/scale {
			return nil
		}
		scale *= peak
		p.wide = append(p.wide, t)
		step *= w
	}
	if !s.finish(p, d, B) {
		return nil
	}
	return p
}

func (p *Flexible) tailRow(a []uint64, x int) {
	a[0] = 1
	step := 1
	for _, t := range p.wide {
		q := x % len(t)
		for j := 1; j < len(t); j++ {
			copy(a[j*step:][:step], a[:step])
		}
		for j := q * step; j < (q+1)*step; j++ {
			a[j] *= t[q]
		}
		x /= len(t)
		step *= len(t)
	}
}

// At each binary output the remaining scales must split into one
// row and one column multiplier after removal of the wide kernel.
func (s *labels) finish(p *Flexible, d []uint64, B int) bool {
	t := make([]uint64, s.n/B)
	p.tailRow(t, 0)
	for i := range B {
		g := uint64(0)
		for j, z := range t {
			x := d[j*B+i]
			if x%z != 0 {
				return false
			}
			g = gcd(g, x/z)
		}
		for j, z := range t {
			p.mid[j*B+i] = d[j*B+i] / z / g
		}
	}
	for x := range s.n {
		i := x % B
		if i == 0 {
			p.tailRow(t, x/B)
		}
		if p.mid[i] > limit/t[0] {
			return false
		}
		u := fraction(mag(s.at(x, 0)), d[i], mag(s.at(i, 0)), p.mid[i]*t[0])
		if u == 0 {
			return false
		}
		neg := (s.at(x, 0) < 0) != (s.at(0, 0) < 0)
		p.rows[x] = slot{s.row[x], signedScale(u, neg)}
		for j, z := range t {
			c := p.mid[j*B+i]
			if c > limit/z || u > limit/(c*z) {
				return false
			}
			num, den := u*c*z, d[j*B+i]
			for y := j * B; y < (j+1)*B; y++ {
				v := s.at(x, y)
				if ((v < 0) != (s.at(0, y) < 0)) != neg {
					return false
				}
				if x != i && !sameRatio(mag(v), mag(s.at(i, y)), num, den) {
					return false
				}
			}
		}
	}
	return true
}

// Stats counts the pair and wide transforms, middle and output
// scales per column. Input sign changes are excluded.
func (p *Flexible) Stats() Stats {
	n := len(p.rows)
	s := Stats{Order: n, Axes: len(p.dual) + len(p.wide), Multiplies: (2 + 2*len(p.dual) + len(p.wide)) * n, Additions: len(p.dual) * n}
	for _, w := range p.wide {
		s.Additions += 2*n - n/len(w)
	}
	return s
}

func (p *Flexible) WorkLen() int { return len(p.rows) }
func (p *Flexible) RetainedBytes() uint64 {
	n := uint64(unsafe.Sizeof(*p)) + uint64(cap(p.rows)+cap(p.cols))*uint64(unsafe.Sizeof(slot{})) + uint64(cap(p.mid))*8
	n += uint64(cap(p.dual)+cap(p.wide)) * uint64(unsafe.Sizeof([]edge{}))
	for _, v := range p.dual {
		n += uint64(cap(v)) * uint64(unsafe.Sizeof(edge{}))
	}
	for _, v := range p.wide {
		n += uint64(cap(v)) * 8
	}
	n += uint64(cap(p.streams)) * uint64(unsafe.Sizeof([]byte{}))
	for _, v := range p.streams {
		n += uint64(cap(v))
	}
	return n
}
