package blockstar

import "math"

// WorkLen returns scratch in int64s. WorkLen(1) suffices for any
// right width by tiling. Invalid parameters return -1.
func (p *Matrix) WorkLen(n int) int {
	if p == nil || p.m <= 0 || n < 1 {
		return -1
	}
	if len(p.jobs) == 0 {
		return 0
	}
	size := p.h + p.w
	if n > math.MaxInt/size {
		return -1
	}
	return n * size
}

// Mul writes the row-major product modulo 2^64. dst, rhs and work
// must not overlap. Pattern sums are recomputed for each right matrix.
// No allocation occurs on a successful call.
func (p *Matrix) Mul(dst, rhs []int64, n int, work []int64) error {
	if p == nil || p.m <= 0 || p.k <= 0 || n <= 0 || len(rhs)/p.k != n || len(rhs)%p.k != 0 ||
		len(dst)/p.m != n || len(dst)%p.m != 0 {
		return ErrShape
	}
	required := p.WorkLen(1)
	if len(work) < required {
		return ErrWork
	}
	if !p.full || required == 0 {
		clear(dst)
	}
	if required == 0 {
		return nil
	}
	if n == 1 {
		p.vector(dst, rhs, work)
		return nil
	}
	tile := min(n, len(work)/required)
	for l := 0; l < n; {
		cols := min(tile, n-l)
		p.tile(dst, rhs, work, n, l, cols)
		l += cols
	}
	return nil
}

func scaled(x, k int64) int64 {
	switch k {
	case 1:
		return x
	case -1:
		return -x
	default:
		return x * k
	}
}

func transfer(dst, src []int64, fresh bool, k int64) {
	if fresh {
		if k == 1 {
			copy(dst, src)
			return
		}
		for i, x := range src {
			dst[i] = scaled(x, k)
		}
	} else {
		for i, x := range src {
			dst[i] += scaled(x, k)
		}
	}
}

func gather(dst, src []int64, perm []int32, q position, fresh bool, k int64) {
	d := len(dst)
	begin := int(q.slot) * d
	src = src[begin : begin+d]
	if q.perm == 0 {
		transfer(dst, src, fresh, k)
		return
	}
	for i := range dst {
		j, negative := signed(perm, int(q.perm), d, i)
		x := scaled(src[j], k)
		if negative {
			x = -x
		}
		if fresh {
			dst[i] = x
		} else {
			dst[i] += x
		}
	}
}

func scatter(dst, src []int64, perm []int32, q position, fresh bool, k int64) {
	d := len(src)
	begin := int(q.slot) * d
	dst = dst[begin : begin+d]
	if q.perm == 0 {
		transfer(dst, src, fresh, k)
		return
	}
	for i, x := range src {
		j, negative := signed(perm, int(q.perm), d, i)
		x = scaled(x, k)
		if negative {
			x = -x
		}
		if fresh {
			dst[j] = x
		} else {
			dst[j] += x
		}
	}
}

func (p *Matrix) vector(dst, b, scratch []int64) {
	h, w := p.h, p.w
	x, z := scratch[:w], scratch[w:w+h]
	start := int32(0)
	for _, t := range p.jobs {
		leaves := p.leaves[start:t.end]
		start = t.end
		if t.row {
			for _, f := range leaves {
				gather(x, b, p.inputs, f.position, f.fresh, f.scale)
			}
		} else {
			gather(x, b, p.inputs, t.position, true, 1)
		}
		at := int(t.kind) * h * w
		for i := range h {
			a := p.table[at : at+w]
			val := a[0] * x[0]
			for j := 1; j < w; j++ {
				val += a[j] * x[j]
			}
			z[i] = val
			at += w
		}

		if t.row {
			scatter(dst, z, p.outputs, t.position, t.fresh, 1)
		} else {
			for _, f := range leaves {
				scatter(dst, z, p.outputs, f.position, f.fresh, f.scale)
			}
		}
	}
}

// Move a tile between the external stride and the short contiguous
// vectors consumed by a pattern. Signed permutations need no table
// expansion and the original weight matrix is never reconstructed.
func moveTile(ext, local []int64, perm []int32, dim, n, first, width int, q position, fresh bool, k int64, write bool) {
	base := int(q.slot) * dim
	for i := range dim {
		j, negative := signed(perm, int(q.perm), dim, i)
		scale := k
		if negative {
			scale = -scale
		}
		off := (base+j)*n + first
		x := ext[off : off+width]
		y := local[i*width : (i+1)*width]
		if write {
			transfer(x, y, fresh, scale)
		} else {
			transfer(y, x, fresh, scale)
		}
	}
}

func (p *Matrix) tile(dst, b, work []int64, n, first, width int) {
	h, w := p.h, p.w
	x, z := work[:w*width], work[w*width:(w+h)*width]
	start := int32(0)
	for _, t := range p.jobs {
		leaves := p.leaves[start:t.end]
		start = t.end
		if t.row {
			for _, f := range leaves {
				moveTile(b, x, p.inputs, w, n, first, width, f.position, f.fresh, f.scale, false)
			}
		} else {
			moveTile(b, x, p.inputs, w, n, first, width, t.position, true, 1, false)
		}
		at := int(t.kind) * h * w
		for i := range h {
			a := p.table[at : at+w]
			y := z[i*width : (i+1)*width]
			for l := range y {
				y[l] = a[0] * x[l]
			}
			for j := 1; j < w; j++ {
				u := x[j*width : (j+1)*width]
				v := a[j]
				for l := range y {
					y[l] += v * u[l]
				}
			}
			at += w
		}

		if t.row {
			moveTile(dst, z, p.outputs, h, n, first, width, t.position, t.fresh, 1, true)
		} else {
			for _, f := range leaves {
				moveTile(dst, z, p.outputs, h, n, first, width, f.position, f.fresh, f.scale, true)
			}
		}
	}
}
