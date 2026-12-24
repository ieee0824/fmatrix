package cyclic

// runAxes describes how the two folded periods meet. A left position t
// pairs with the right position (a*t+b) mod d, h times per input cycle.
type runAxes struct {
	d, a, b, h uint32
}

func axes(x, y *runSignal, k uint32) runAxes {
	d := x.period
	if d != y.period {
		d = gcd(d, y.period)
	}
	h := k / (x.period / d * y.period)
	if d == 1 {
		return runAxes{d: 1, h: h}
	}
	a := productMod(y.step, x.step, d)
	_, b := divmod(uint64(y.step)*uint64(x.offset)+uint64(y.offset), d)
	return runAxes{d, a, b, h}
}

// Jump is the coefficient of a strict prefix. Int32 differences must
// be widened before subtraction.
func jump(s *runSignal, cuts []Run, i int) int64 {
	v := s.last
	if i+1 < len(cuts) {
		v = cuts[i+1].Value
	}
	return int64(cuts[i].Value) - int64(v)
}

// Adding all entries of one residue class converts each prefix [0,t)
// to a constant floor(t/d) plus a prefix of length t mod d.
func floorLevel(s *runSignal, cuts []Run, d uint32) int64 {
	if s.period == d {
		return int64(s.last)
	}
	c := int64(s.last) * int64(s.period/d)
	for i, v := range cuts {
		c += jump(s, cuts, i) * int64(uint32(v.End)/d)
	}
	return c
}

// sum X'_i*Y'_{a*i+b}. Both totals are unchanged when folding. Products
// of amplitudes are evaluated modulo 2^64; PrepareRuns certifies the
// final signed answer even if individual expanded terms wrap.
func rectangles(x, y *runSignal, u, v []Run, z runAxes, hits counter) int64 {
	if z.d == 1 {
		return x.total * y.total * int64(z.h)
	}
	cx, cy := floorLevel(x, u, z.d), floorLevel(y, v, z.d)
	sum := cx*y.total + cy*(x.total-int64(z.d)*cx)
	for i, s := range u {
		end := uint32(s.End)
		if end >= z.d {
			end %= z.d
		}
		if end == 0 {
			continue
		}
		var part int64
		for j, t := range v {
			width := uint32(t.End)
			if width >= z.d {
				width %= z.d
			}
			if width != 0 {
				part += int64(hits(end, z.d, z.a, z.b, width)) * jump(y, v, j)
			}
		}
		sum += jump(x, u, i) * part
	}
	return sum * int64(z.h)
}

func (p RunPlan) simpleRow(dst []int64, i int, hits counter) {
	x := &p.a.items[i]
	u := p.a.cuts[x.lo:x.hi]
	for j := range p.b.items {
		y := &p.b.items[j]
		v := p.b.cuts[y.lo:y.hi]
		z := axes(x, y, p.a.k)
		if hits != nil {
			dst[j] = rectangles(x, y, u, v, z, hits)
		} else if z.d > 1 && x.period == y.period && (z.a == 1 || z.a == z.d-1) {
			dst[j] = ordered(x, y, u, v, z)
		} else {
			dst[j] = rectangles(x, y, u, v, z, rectangle)
		}
	}
}

// Mul overwrites the row-major product using no scratch arrays. For a
// row and column with u and v stored boundaries it performs at most
// u*v rectangle counts, each requiring O(log k) word operations.
// Equal periods with equal or opposite normalized steps use an
// O(u+v+1) simultaneous traversal instead.
func (p RunPlan) Mul(dst []int64) error {
	return p.multiply(dst, nil)
}

func (p RunPlan) multiply(dst []int64, hits counter) error {
	m, _, n := p.Dims()
	if n == 0 || len(dst)/n != m || len(dst)%n != 0 {
		return ErrShape
	}
	for i := range m {
		p.simpleRow(dst[i*n:(i+1)*n], i, hits)
	}
	return nil
}

// Visit overwrites the first n values of row once per output row.
// The callback must not retain this slice. Its first error is returned.
func (p RunPlan) Visit(row []int64, emit func(int, []int64) error) error {
	m, _, n := p.Dims()
	if n == 0 || len(row) < n || emit == nil {
		return ErrShape
	}
	row = row[:n:n]
	for i := range m {
		p.simpleRow(row, i, nil)
		if err := emit(i, row); err != nil {
			return err
		}
	}
	return nil
}
