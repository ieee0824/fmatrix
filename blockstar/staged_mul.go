package blockstar

// Mul writes dst=A*x with n right-hand columns. All three slices must
// be disjoint. The computation agrees with the exact product modulo 2^64.
func (p *Staged) Mul(dst, x []int64, n int, work []int64) error {
	if p == nil || p.k <= 0 || n <= 0 || len(x)/p.k != n || len(x)%p.k != 0 || len(dst)/p.m != n || len(dst)%p.m != 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	if !p.full {
		clear(dst)
	}
	if p.work == 0 {
		return nil
	}
	tile := min(n, len(work)/p.work)
	for j := 0; j < n; {
		w := min(tile, n-j)
		p.tile(dst, x, work, n, j, w)
		j += w
	}
	return nil
}

func stageDense(dst, x, a []int64, in, out, n int) {
	if n == 1 {
		for i := range out {
			row := a[i*in:][:in]
			q := row[0] * x[0]
			for j := 1; j < in; j++ {
				q += row[j] * x[j]
			}
			dst[i] = q
		}
		return
	}
	if n == 4 {
		for i := range out {
			var u, v, w, z int64
			for j, c := range a[i*in:][:in] {
				s := x[4*j:][:4]
				u += c * s[0]
				v += c * s[1]
				w += c * s[2]
				z += c * s[3]
			}
			d := dst[4*i:][:4]
			d[0], d[1], d[2], d[3] = u, v, w, z
		}
		return
	}
	for i := range out {
		row := a[i*in:][:in]
		d := dst[i*n:][:n]
		for j := range d {
			d[j] = row[0] * x[j]
		}
		for k := 1; k < in; k++ {
			u := x[k*n:][:n]
			for j, z := range u {
				d[j] += row[k] * z
			}
		}
	}
}
func (p *Staged) tile(dst, x, w []int64, n, first, t int) {
	a, b := w[:p.peak*t], w[p.peak*t:][:p.peak*t]
	for _, q := range p.cols {
		v := a[:p.w*t]
		if t == n && q.perm == 0 {
			v = x[int(q.slot)*p.w*t:][:p.w*t]
		} else if n == 1 {
			gather(v, x, p.inputs, q.position, true, 1)
		} else {
			moveTile(x, v, p.inputs, p.w, n, first, t, q.position, true, 1, false)
		}
		c := p.chains[q.kind]
		at := q.start * t
		for j := range q.upto {
			h := c.Widths[j+1]
			z := w[at:][:h*t]
			stageDense(z, v, c.Factors[j], c.Widths[j], h, t)
			v = z
			at += h * t
		}
	}

	for _, q := range p.rows {
		c := p.chains[q.kind]
		l := p.links[q.start:q.end]
		v, z := a, b
		fresh := true
		for j := l[0].layer; ; j++ {
			h := c.Widths[j]
			in := v[:h*t]
			for len(l) > 0 && l[0].layer == j {
				e := l[0]
				l = l[1:]
				if j > 0 {
					transfer(in, w[e.offset*t:][:h*t], fresh, e.scale)
				} else if n == 1 {
					gather(in, x, p.inputs, e.position, fresh, e.scale)
				} else {
					moveTile(x, in, p.inputs, p.w, n, first, t, e.position, fresh, e.scale, false)
				}
				fresh = false
			}
			if j == len(c.Factors) {
				break
			}
			stageDense(z, v, c.Factors[j], h, c.Widths[j+1], t)
			v, z = z, v
		}
		out := v[:p.h*t]
		if n == 1 {
			scatter(dst, out, p.outputs, q.position, q.fresh, 1)
		} else {
			moveTile(dst, out, p.outputs, p.h, n, first, t, q.position, q.fresh, 1, true)
		}
	}
}
