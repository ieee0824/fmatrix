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
		update(d, d, x, 1)
	} else {
		update(d, d, x, -1)
	}
}

// Mul computes the sparse row product EF and applies the right and
// left inverses in dependency order. It overwrites c without scratch.
func (p *Plan) Mul(c []float32) {
	if len(c) != p.m*p.n {
		panic(ErrShape)
	}
	l, n := &p.left, p.n
	for pos := 0; pos < p.m; pos++ {
		i := l.vertex(pos)
		row := c[i*n : (i+1)*n]
		link := l.parent[i]
		p.denseRow(row, parentRow(c, n, link), i, link < 0)
	}
}

func (p *Plan) denseRow(row, base []float32, i int, neg bool) {
	l, r := &p.left, &p.right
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
	if base != nil {
		if neg {
			update(row, row, base, -1)
		} else {
			update(row, row, base, 1)
		}
	}
}

// MulLeft multiplies the compressed left factor by any dense k by n
// right operand. The two slices must be disjoint. This also provides
// a one-sided baseline without reconstructing a dense copy of A.
func (p *Plan) MulLeft(c, b []float32) {
	if len(c) != p.m*p.n || len(b) != p.k*p.n {
		panic(ErrShape)
	}
	p.Left().Mul(c, b, p.n)
}

// update writes one row. base can alias dst.
func update(dst, base, src []float32, x float32) {
	for j := vectorUpdate(dst, base, src, x); j < len(src); j++ {
		dst[j] = base[j] + float32(x*src[j])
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
	for j := vectorShift(dst, src, v); j < len(src); j++ {
		dst[j] = src[j] + v
	}
}

// MulRuns uses a bitmap to skip unchanged right prefixes. On a general
// right forest it delegates to Mul. Supply at least ScratchWords words.
// The scratch contents need not be zero. c must have exactly m*n elements.
func (p *Plan) MulRuns(c []float32, scratch []uint64) {
	p.product(c, scratch, false)
}

func (p *Plan) product(c []float32, scratch []uint64, merge bool) {
	if len(p.reset) == 0 {
		p.Mul(c)
		return
	}
	merge = merge && p.stats.ColLinks == p.n-1
	words := len(p.reset)
	if merge && !p.wide {
		words = 0
	}
	if len(c) != p.m*p.n || len(scratch) < words {
		panic(ErrShape)
	}
	mark := scratch[:words]
	l, n := &p.left, p.n
	for pos := 0; pos < p.m; pos++ {
		i := l.vertex(pos)
		d := c[i*n : (i+1)*n]
		link := l.parent[i]
		base := parentRow(c, n, link)
		if merge && l.offset[i+1]-l.offset[i] <= 2 {
			p.mergeRow(d, base, i, link < 0)
		} else {
			p.markRow(d, base, i, link < 0, mark)
		}
	}
}

func (p *Plan) markRow(d, base []float32, i int, neg bool, mark []uint64) {
	l, r := &p.left, &p.right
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
	start := 0
	var v float32
	for w, active := range mark {
		resets := p.reset[w]
		for u := active | resets; u != 0; u &= u - 1 {
			j := w*64 + bits.TrailingZeros64(u)
			if start < j {
				fill(d, base, start, j, v, neg)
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
	fill(d, base, start, len(d), v, neg)
}
