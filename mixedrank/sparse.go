package mixedrank

import (
	"slices"
	"unsafe"
)

// sparse stores each original pivot column densely and only nonzero
// interpolation coefficients. One stopping offset per external vector
// and one pivot index per nonzero interpolation multiply are explicit.
type sparse[T value] struct {
	program[T]
	pivot  []uint32
	end    []int
	active int
}
type Sparse struct{ sparse[uint16] }
type SparseInteger struct{ sparse[int64] }

// Sparse creates a second program from the same pivots. The smaller
// multiplication count need not imply fewer bytes or less elapsed time.
func (p *Matrix) Sparse() *Sparse         { return &Sparse{prune(&p.program)} }
func (p *Integer) Sparse() *SparseInteger { return &SparseInteger{prune(&p.program)} }

func (p *sparse[T]) RetainedBytes() uint64 {
	return p.program.RetainedBytes() + uint64(unsafe.Sizeof(*p)-unsafe.Sizeof(p.program)) +
		4*uint64(cap(p.pivot)) + uint64(unsafe.Sizeof(int(0)))*uint64(cap(p.end))
}
func (p *sparse[T]) Multiplies() int { return len(p.coeff) }
func (p *sparse[T]) Additions() int  { return len(p.coeff) - p.active }

func prune[T value](p *program[T]) sparse[T] {
	var nz, dense int
	for _, j := range p.jobs {
		dense += j.dim * j.r
		for _, w := range p.coeff[j.coeff+j.r*j.dim:][:j.r*(j.d-j.r)] {
			if w != 0 {
				nz++
			}
		}
	}
	out := sparse[T]{
		program: program[T]{shape: p.shape, peak: p.peak, jobs: slices.Clone(p.jobs),
			indices: slices.Clone(p.indices), coeff: make([]T, 0, dense+nz)},
		end: make([]int, len(p.indices)), pivot: make([]uint32, 0, nz),
	}
	seen := make([]bool, p.shape.Rows)

	for q, j := range p.jobs {
		dst := &out.jobs[q]
		dst.coeff = len(out.coeff)
		x := p.coeff[j.coeff:]
		out.coeff = append(out.coeff, x[:j.dim*j.r]...)
		w := x[j.dim*j.r:]
		if j.row {
			dst.fresh = !seen[j.base]
			for v := range j.dim {
				seen[j.base+v] = true
			}
		}
		for k, idx := range p.indices[j.indices:][:j.d] {
			at := len(out.pivot)
			if k >= j.r {
				for h, v := range w[:j.r] {
					if v != 0 {
						out.pivot = append(out.pivot, uint32(h))
						out.coeff = append(out.coeff, v)
					}
				}
				w = w[j.r:]
			}
			out.end[j.indices+k] = len(out.pivot)
			if j.row {
				continue
			}
			if idx < 0 {
				idx = ^idx
			}
			if (k < j.r || len(out.pivot) > at) && !seen[idx] {
				seen[idx] = true
				idx = ^idx
			}
			out.indices[j.indices+k] = idx
		}
	}
	for _, on := range seen {
		if on {
			out.active++
		}
	}
	out.full = out.active == out.shape.Rows
	return out
}

// Exact field multiplication uses a wide accumulator per output for
// one column. All dot products contain at most Cols terms. With 16-bit
// residues and dimensions <= MaxInt32 these fit in uint64. Intermediate
// pivot results are reduced before the second contraction.
func (a *Sparse) WorkLen() int {
	if a == nil {
		return 0
	}
	return a.shape.Rows + a.peak
}
func (a *SparseInteger) WorkLen() int {
	if a == nil {
		return 0
	}
	return a.peak
}

// Mul writes a row-major product over the prime field for n right
// columns. Arbitrary uint16 right entries are read modulo Prime.
// The slices must be disjoint. Reuse the same work for all columns.
func (p *Sparse) Mul(dst, b []uint16, n int, work []uint64) error {
	if p == nil || !p.sizes(len(dst), len(b), n) || len(work) < p.WorkLen() {
		return ErrWork
	}
	return sparseField(&p.sparse, dst, b, n, work, nil)
}
func sparseField(p *sparse[uint16], dst, b []uint16, n int, work []uint64, extra *multiples[uint16]) error {
	y, tmp := work[:p.shape.Rows], work[p.shape.Rows:]
	for h := range n {
		if !p.full {
			clear(y)
		}
		applySparse(p, y, 1, b[h:], n, tmp, true, extra)
		for i, v := range y {
			dst[i*n+h] = uint16(v % Prime)
		}
	}
	return nil
}

// Mul writes the exact product modulo 2^64. The result agrees with
// signed arithmetic whenever the mathematical output fits int64.
// Input, output and work must not overlap.
func (p *SparseInteger) Mul(dst, b []int64, n int, work []int64) error {
	if p == nil || !p.sizes(len(dst), len(b), n) || len(work) < p.WorkLen() {
		return ErrWork
	}
	return sparseInt(&p.sparse, dst, b, n, work, nil)
}
func sparseInt(p *sparse[int64], dst, b []int64, n int, work []int64, extra *multiples[int64]) error {
	if !p.full {
		clear(dst)
	}
	for h := range n {
		applySparse(p, dst[h:], n, b[h:], n, work, false, extra)
	}
	return nil
}

func applySparse[T value, A int64 | uint64](p *sparse[T], dst []A, ld int, src []T, ls int, work []A, mod bool, extra *multiples[T]) {
	for _, j := range p.jobs {
		ids := p.indices[j.indices:][:j.d]
		r, d := j.r, j.dim
		x := p.coeff[j.coeff:]
		c, weights := x[:r*d], x[r*d:]
		z := work[:r]
		ends := p.end[j.indices:][:j.d]
		at := ends[r-1]
		if j.row {
			for h, i := range ids[:r] {
				z[h] = A(src[i*ls])
			}
			for k, i := range ids[r:] {
				u := A(src[i*ls])
				if extra != nil {
					k := j.indices + r + k
					for idx := extra.start[k]; idx < extra.start[k+1]; idx++ {
						u += A(extra.ratio[idx]) * A(src[extra.ids[idx]*ls])
					}
					if mod {
						u %= Prime
					}
				}
				next := ends[k+r]
				for q, h := range p.pivot[at:next] {
					z[h] += A(weights[q]) * u
				}
				weights = weights[next-at:]
				at = next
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
					next := ends[k]
					if at == next {
						continue
					}
					y = A(weights[0]) * z[p.pivot[at]]
					for q, h := range p.pivot[at+1 : next] {
						y += A(weights[1+q]) * z[h]
					}
					weights = weights[next-at:]
					at = next
				}
				if extra != nil && k >= r {
					at := j.indices + k
					if mod {
						y %= Prime
					}
					for idx := extra.start[at]; idx < extra.start[at+1]; idx++ {
						id, v := extra.ids[idx], A(extra.ratio[idx])*y
						if id < 0 {
							dst[(^id)*ld] = v
						} else {
							dst[id*ld] += v
						}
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
