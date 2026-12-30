package factorgrid

import (
	"errors"
	"math/bits"
	"unsafe"
)

// ErrParity means that no parity core with integral exterior
// scales exists. Use Compile or CompileShared for other positive cores.
var ErrParity = errors.New("factorgrid: expected parity grid with a single integer base")
var ErrMethod = errors.New("factorgrid: invalid parity method")

// Parity is an implicit integer matrix program. The only core
// coefficient is Q-1. Physical endpoint maps include signs, copies
// and scales. Application, also transposed, needs N int64 elements.
type Parity struct {
	rows, cols []place
	n, k       int
	d          int64
	method     ParityMethod
}

// CompileParity recognizes a binary core after removal of proportional
// copies and row/column scales. With pi the parity of a vertex and H
// Hamming distance, the core must be
//
//	B[x,y] = Q^((H(x,y) + pi(y) - pi(x))/2), Q >= 2.
//
// Both endpoint permutations are unknown. No logarithms, roots or
// floating point operations are needed. Total time O(m*n), auxiliary
// space O(m+n) on fixed-word inputs.
func CompileParity(a []int64, m, n int, method ParityMethod) (*Parity, error) {
	if method > EndOverlap {
		return nil, ErrMethod
	}
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	l := v.connect(row, col)
	if len(l.Axes) == 0 {
		return nil, ErrParity
	}
	for _, g := range l.Axes {
		if g != (Axis{2, 2}) {
			return nil, ErrParity
		}
	}
	rr, cc := representatives(l.Row, l.Height), representatives(l.Col, l.Width)
	q, flip := parityRatio(v, rr, cc)
	if q == 0 {
		return nil, ErrParity
	}
	// Try the two possible orientations of the origin. Row-first
	// normalization would silently discard some integer-scaled grids.
	var powers [bits.UintSize]uint64
	powers[0] = 1
	for i := 1; i <= (len(l.Axes)+1)/2; i++ {
		h, x := bits.Mul64(powers[i-1], q)
		if h != 0 || x > 1<<63 {
			return nil, ErrParity
		}
		powers[i] = x
	}
	p := &Parity{make([]place, m), make([]place, n), l.Width, len(l.Axes), int64(q - 1), method}
	for high := 1; high >= 0; high-- {
		if !p.endpoints(v, l, rr, cc, flip, high, powers[:]) {
			continue
		}
		addressParity(p.cols, l.Width, flip, high, false)
		addressParity(p.rows, l.Height, 0, high, method != DisjointPairs)
		return p, nil
	}
	return nil, ErrParity
}

func representatives(labels []int, n int) []int {
	rep := make([]int, n)
	for i, z := range labels {
		rep[z] = i
	}
	return rep
}

// Return a*b/(c*d) if it is an integer in [2,2^63], else zero.
func baseQuotient(a, b, c, d uint64) uint64 {
	g := gcd(a, c)
	a, c = a/g, c/g
	if b%c != 0 {
		return 0
	}
	b /= c
	g = gcd(a, d)
	a, d = a/g, d/g
	if b%d != 0 {
		return 0
	}
	hi, q := bits.Mul64(a, b/d)
	if hi != 0 || q < 2 || q > 1<<63 {
		return 0
	}
	return q
}

// Each binary cross ratio is unaffected by external multipliers.
// All must be Q or 1/Q. Match the column bits so each becomes 1/Q.
func parityRatio(v view, rr, cc []int) (uint64, int) {
	q, flip := uint64(0), 0
	for i := 1; i < len(rr); i *= 2 {
		a, b, c, d := v.at(0, 0), v.at(rr[i], cc[i]), v.at(0, cc[i]), v.at(rr[i], 0)
		r := baseQuotient(c, d, a, b)
		if r == 0 {
			r = baseQuotient(a, b, c, d)
			flip |= i
		}
		if r == 0 || i > 1 && r != q {
			return 0, 0
		}
		q = r
	}
	return q, flip
}

// A/B has rank one over the rationals. Check that its two reference
// lines are integral, then that the product of their GCDs is divisible
// by the pivot. This gives integral multipliers for ALL physical
// entries including unequal numbers of copies, with no dense quotient.
func (p *Parity) endpoints(v view, l Layout, rr, cc []int, flip, high int, powers []uint64) bool {
	ref := cc[flip]
	pivot := v.at(0, ref)
	g := uint64(0)
	for i, z := range l.Row {
		d := powers[(bits.OnesCount(uint(z))+1-high)/2]
		a := v.at(i, ref)
		if a%d != 0 {
			return false
		}
		g = gcd(g, a/d)
	}
	for j, z := range l.Col {
		d := powers[(bits.OnesCount(uint(z^flip))+high)/2]
		a := v.at(0, j)
		if a%d != 0 || a/d%(pivot/g) != 0 {
			return false
		}
		word := z
		if cc[z] != j {
			word = ^z
		}
		p.cols[j] = place{word, signed(a/d/(pivot/g), v.a[j]^v.a[0] < 0)}
	}
	for i, z := range l.Row {
		d := powers[(bits.OnesCount(uint(z))+1-high)/2]
		word := z
		if rr[z] != i {
			word = ^z
		}
		p.rows[i] = place{word, signed(v.at(i, ref)/d/g, v.a[i*v.rs] < 0)}
	}
	return true
}

// Delete bit zero and invert the binary reflected Gray code. The
// remaining bits name the high endpoint in the adjacent-pair basis.
// The two choices of low partner differ by all h-1 mask bits.
func addressParity(pos []place, n, flip, high int, last bool) {
	h := n / 2
	for i, r := range pos {
		z := r.index() ^ flip
		v := z >> 1
		for step := 1; step < bits.UintSize; step *= 2 {
			v ^= v >> step
		}
		if bits.OnesCount(uint(z))&1 != high {
			v += h
			if last {
				v ^= h - 1
			}
		}
		if r.word < 0 {
			v = ^v
		}
		pos[i].word = v
	}
}

// Stats counts physical endpoint multiplications, even by 1. For
// the core alone subtract the two physical dimensions, and also
// subtract the input copies from additions.
func (p *Parity) Stats() Stats          { return p.stats(len(p.cols)) }
func (p *Parity) TransposeStats() Stats { return p.stats(len(p.rows)) }
func (p *Parity) stats(input int) Stats {
	k, n := p.k, p.n
	s := Stats{CoreRows: n, CoreCols: n, Factors: k, Coefficients: 1,
		Additions: input - n + k*n, Multiplies: len(p.cols) + len(p.rows)}
	if p.d != 1 {
		s.Multiplies += k * (n / 2)
	}
	switch p.method {
	case DisjointPairs:
		s.Additions -= k / 2 * n / 4
	case Overlap, FusedOverlap, EndOverlap:
		s.Additions -= (k - 1) * n / 4
	}
	return s
}
func (p *Parity) WorkLen() int { return p.n }
func (p *Parity) Base() uint64 { return uint64(p.d) + 1 }
func (p *Parity) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + (uint64(cap(p.rows))+uint64(cap(p.cols)))*uint64(unsafe.Sizeof(place{}))
}

// Mul has the same workspace, batch and wraparound contract as Matrix.Mul.
func (p *Parity) Mul(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, false)
}

// MulTranspose applies the exact transpose, including physical scales.
func (p *Parity) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, true)
}

func (p *Parity) apply(y, x []int64, width int, work []int64, tr bool) error {
	if p == nil || p.n == 0 || width < 1 {
		return ErrShape
	}
	in, out := p.cols, p.rows
	if tr {
		in, out = out, in
	}
	if len(x)/width != len(in) || len(y)/width != len(out) || len(x)%width != 0 || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.n {
		return ErrWork
	}
	h := p.n / 2
	a, b := work[:h], work[h:p.n]
	swap := 0
	if p.method.overlap() && p.k&1 != 0 {
		swap = h
	}
	// Conjugating by a common flip of bit zero transposes the core.
	// For transposed endpoints exchange the halves and convert the
	// last-axis partner labels to first-axis labels, or vice versa.
	remap := tr && p.method != DisjointPairs
	if tr {
		a, b = b, a
	}
	if remap {
		swap ^= h - 1
	}
	for j := range width {
		for i := len(in) - 1; i >= 0; i-- {
			s := in[i]
			t := s.index()
			if remap && t >= h {
				t ^= h - 1
			}
			z := x[i*width+j] * s.scale
			if s.word < 0 {
				work[t] += z
			} else {
				work[t] = z
			}
		}
		switch p.method {
		case AxisByAxis:
			singleParity(a, b, p.d)
		case DisjointPairs:
			pairedParity(a, b, p.d)
		case Overlap:
			overlapParity(a, b, p.d)
		case EndOverlap:
			endParity(a, b, p.d)
		case FusedOverlap:
			fusedParity(a, b, p.d)
		}
		for i, s := range out {
			t := s.index()
			if remap && t >= h {
				t ^= h - 1
			}
			y[i*width+j] = s.scale * work[t^swap]
		}
	}
	return nil
}
