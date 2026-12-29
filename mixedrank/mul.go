package mixedrank

// Exact field multiplication uses a wide accumulator per output for
// one column. All dot products contain at most Cols terms. With 16-bit
// residues and dimensions <= MaxInt32 these fit in uint64. Intermediate
// pivot results are reduced before the second contraction.
func (a *Matrix) WorkLen() int {
	if a == nil {
		return 0
	}
	return a.shape.Rows + a.peak
}
func (a *Integer) WorkLen() int {
	if a == nil {
		return 0
	}
	return a.peak
}

func (p *program[T]) sizes(m, k, n int) bool {
	return n > 0 && p.shape.Rows > 0 && p.shape.Cols > 0 && k/n == p.shape.Cols && k%n == 0 && m/n == p.shape.Rows && m%n == 0
}

// Mul writes a row-major product over the prime field for n right
// columns. Arbitrary uint16 right entries are read modulo Prime.
// The slices must be disjoint. Reuse the same work for all columns.
func (p *Matrix) Mul(dst, b []uint16, n int, work []uint64) error {
	if p == nil || !p.sizes(len(dst), len(b), n) || len(work) < p.WorkLen() {
		return ErrWork
	}
	y, tmp := work[:p.shape.Rows], work[p.shape.Rows:]
	for h := range n {
		if !p.full {
			clear(y)
		}
		apply(&p.program, y, 1, b[h:], n, tmp, true)
		for i, v := range y {
			dst[i*n+h] = uint16(v % Prime)
		}
	}
	return nil
}

// Mul writes the exact product modulo 2^64. The result agrees with
// signed arithmetic whenever the mathematical output fits int64.
// Input, output and work must not overlap.
func (p *Integer) Mul(dst, b []int64, n int, work []int64) error {
	if p == nil || !p.sizes(len(dst), len(b), n) || len(work) < p.WorkLen() {
		return ErrWork
	}
	if !p.full {
		clear(dst)
	}
	for h := range n {
		apply(&p.program, dst[h:], n, b[h:], n, work, false)
	}
	return nil
}

// The first factor has identity columns, so no multiplications by
// the implicit identity are executed. An output's first contribution
// is assigned, avoiding an addition to a zero accumulator.
func apply[T value, A int64 | uint64](p *program[T], dst []A, ld int, src []T, ls int, work []A, mod bool) {
	for _, j := range p.jobs {
		ids := p.indices[j.indices:][:j.d]
		r, d := j.r, j.dim
		x := p.coeff[j.coeff:]
		c, weights := x[:r*d], x[r*d:][:r*(j.d-r)]
		z := work[:r]
		if j.row {
			// C * (x[pivots] + B*x[rest])
			for h, i := range ids[:r] {
				z[h] = A(src[i*ls])
			}
			for k, i := range ids[r:] {
				u := A(src[i*ls])
				for h, v := range weights[k*r:][:r] {
					z[h] += A(v) * u
				}
			}

			for h, y := range z {
				if mod {
					y %= Prime
				}
				col := c[h*d:][:d]
				if h == 0 && j.fresh {
					for q, v := range col {
						dst[(j.base+q)*ld] = A(v) * y
					}
				} else {
					for q, v := range col {
						dst[(j.base+q)*ld] += A(v) * y
					}
				}
			}
		} else {
			// [I; B^T] * C^T * x. Complemented indices are first writes.
			for h := range r {
				col := c[h*d:][:d]
				y := A(col[0]) * A(src[j.base*ls])
				for q := 1; q < d; q++ {
					y += A(col[q]) * A(src[(j.base+q)*ls])
				}
				if mod {
					y %= Prime
				}
				z[h] = y
			}
			for k, i := range ids {
				var y A
				if k < r {
					y = z[k]
				} else {
					col := weights[(k-r)*r:][:r]
					y = A(col[0]) * z[0]
					for h := 1; h < r; h++ {
						y += A(col[h]) * z[h]
					}
				}
				if i < 0 {
					dst[(^i)*ld] = y
				} else {
					dst[i*ld] += y
				}
			}
		}
	}
}
