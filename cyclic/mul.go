package cyclic

type counter func(n, m, a, b, t uint32) uint32

// In each residue class mod d, every position of the left period
// meets each compatible position of the right one time per lcm.
// The folded signal has a baseline plus the same signed jump over a
// prefix of length width mod d.
func fold(x *signal, d uint32) (int64, uint32) {
	whole := x.width / d
	return int64(x.out)*int64(x.period/d) + (int64(x.in)-int64(x.out))*int64(whole), x.width - whole*d
}

func dot(x, y *signal, k uint32, hits counter) int64 {
	d := x.period
	baseX, baseY := int64(x.out), int64(y.out)
	u, v := x.width, y.width
	repeats := uint32(1)
	if x.period != y.period {
		d = gcd(x.period, y.period)
		cycle := x.period / d * y.period // lcm divides k
		repeats = k / cycle
		if d == 1 {
			return x.total * y.total * int64(repeats)
		}
		baseX, u = fold(x, d)
		baseY, v = fold(y, d)
	} else if d != k {
		repeats = k / d
	}
	// On the left step and offset are the inverse permutation.
	// All intermediate amplitude arithmetic is modulo 2^64. Prepare
	// certifies the final signed value even across large cancellations.
	sum := baseX * y.total
	if u != 0 {
		part := int64(u) * baseY
		if v != 0 {
			a := productMod(y.step, x.step, d)
			_, b := divmod(uint64(y.step)*uint64(x.offset)+uint64(y.offset), d)
			c := hits(u, d, a, b, v)
			part += int64(c) * (int64(y.in) - int64(y.out))
		}
		sum += (int64(x.in) - int64(x.out)) * part
	}
	return sum * int64(repeats)
}

// Mul overwrites an m*n row-major buffer. No additional storage is
// allocated, and neither input is decompressed.
func (p Plan) Mul(dst []int64) error { return p.multiply(dst, rectangle) }

func (p Plan) multiply(dst []int64, hits counter) error {
	m, _, n := p.Dims()
	if n == 0 || len(dst)/n != m || len(dst)%n != 0 {
		return ErrShape
	}
	for i := range p.a.items {
		p.row(dst[i*n:(i+1)*n], i, hits)
	}
	return nil
}

func (p Plan) row(dst []int64, i int, hits counter) {
	x := &p.a.items[i]
	for j := range p.b.items {
		dst[j] = dot(x, &p.b.items[j], p.a.k, hits)
	}
}

// Visit delivers one result row at a time. Work must contain at
// least n int64 values. The callback may not retain the ephemeral
// slice. Its first error is returned immediately.
func (p Plan) Visit(work []int64, emit func(i int, row []int64) error) error {
	m, _, n := p.Dims()
	if n == 0 || len(work) < n || emit == nil {
		return ErrShape
	}
	row := work[:n:n]
	for i := range m {
		p.row(row, i, rectangle)
		if err := emit(i, row); err != nil {
			return err
		}
	}
	return nil
}
