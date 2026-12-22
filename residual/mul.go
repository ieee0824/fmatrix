package residual

import "math/bits"

func (f forest) restore(x []float32) {
	for pos := range f.parent {
		j := f.vertex(pos)
		link := f.parent[j]
		if link > 0 {
			x[j] += x[link-1]
		} else if link < 0 {
			x[j] -= x[-link-1]
		}
	}
}

func parentRow(c []float32, w int, link int32) []float32 {
	if link == 0 {
		return nil
	}
	if link < 0 {
		link = -link
	}
	r := int(link) - 1
	return c[r*w : (r+1)*w]
}

func restoreRow(c []float32, i, w int, link int32) {
	if link == 0 {
		return
	}
	d := c[i*w : (i+1)*w]
	x := parentRow(c, w, link)
	if link > 0 {
		for j, v := range x {
			d[j] += v
		}
	} else {
		for j, v := range x {
			d[j] -= v
		}
	}
}

// Mul computes the sparse row product EF and applies the right and
// left inverses in dependency order. It overwrites c without scratch.
func (p *Plan) Mul(c []float32) {
	if len(c) != p.m*p.n {
		panic(ErrShape)
	}
	l, r, n := &p.left, &p.right, p.n
	for pos := 0; pos < p.m; pos++ {
		i := l.vertex(pos)
		row := c[i*n : (i+1)*n]
		clear(row)
		for a := l.offset[i]; a < l.offset[i+1]; a++ {
			t, x := l.index[a], l.value[a]
			for b := r.offset[t]; b < r.offset[t+1]; b++ {
				row[r.index[b]] += x * r.value[b]
			}
		}
		if p.stats.ColLinks != 0 {
			r.forest.restore(row)
		}
		restoreRow(c, i, n, l.parent[i])
	}
}

// MulLeft multiplies the compressed left factor by any dense k by n
// right operand. The two slices must be disjoint. This also provides
// a one-sided baseline without reconstructing a dense copy of A.
func (p *Plan) MulLeft(c, b []float32) {
	if len(c) != p.m*p.n || len(b) != p.k*p.n {
		panic(ErrShape)
	}
	l, n := &p.left, p.n
	for pos := 0; pos < p.m; pos++ {
		i := l.vertex(pos)
		row := c[i*n : (i+1)*n]
		clear(row)
		for a := l.offset[i]; a < l.offset[i+1]; a++ {
			t, x := int(l.index[a]), l.value[a]
			axpy(row, b[t*n:(t+1)*n], x)
		}
		restoreRow(c, i, n, l.parent[i])
	}
}

func axpy(out, in []float32, x float32) {
	for j, y := range in {
		out[j] += x * y
	}
}

func fill(d, base []float32, start, end int, v float32, neg bool) {
	dst := d[start:end]
	if base == nil {
		if v == 0 {
			clear(dst)
		} else {
			for j := range dst {
				dst[j] = v
			}
		}
		return
	}
	src := base[start:end]
	if neg {
		for j, x := range src {
			dst[j] = v - x
		}
	} else if v == 0 {
		copy(dst, src)
	} else {
		addScalar(dst, src, v)
	}
}

func addScalar(dst, src []float32, v float32) {
	for j, x := range src {
		dst[j] = x + v
	}
}

// MulRuns uses a bitmap to skip unchanged right prefixes. On a general
// right forest it delegates to Mul. Supply at least ScratchWords words.
// The scratch contents need not be zero. c must have exactly m*n elements.
func (p *Plan) MulRuns(c []float32, scratch []uint64) {
	if len(p.reset) == 0 {
		p.Mul(c)
		return
	}
	if len(c) != p.m*p.n || len(scratch) < len(p.reset) {
		panic(ErrShape)
	}
	mark := scratch[:len(p.reset)]
	l, r, n := &p.left, &p.right, p.n
	for pos := 0; pos < p.m; pos++ {
		i := l.vertex(pos)
		d := c[i*n : (i+1)*n]
		clear(mark)
		// d only holds defined values at marked columns. On the first
		// contribution no previous value of d is read.
		for a := l.offset[i]; a < l.offset[i+1]; a++ {
			t, x := l.index[a], l.value[a]
			for b := r.offset[t]; b < r.offset[t+1]; b++ {
				j := r.index[b]
				mask := uint64(1) << (j & 63)
				w := j >> 6
				if mark[w]&mask == 0 {
					d[j] = x * r.value[b]
					mark[w] |= mask
				} else {
					d[j] += x * r.value[b]
				}
			}
		}
		link := l.parent[i]
		base := parentRow(c, n, link)
		start := 0
		var v float32
		for w, active := range mark {
			resets := p.reset[w]
			for u := active | resets; u != 0; u &= u - 1 {
				j := w*64 + bits.TrailingZeros64(u)
				if start < j {
					fill(d, base, start, j, v, link < 0)
				}
				first := u & -u
				if resets&first != 0 {
					v = 0
				}
				if active&first != 0 {
					v += d[j]
				}
				start = j
			}
		}
		fill(d, base, start, n, v, link < 0)
	}
}
