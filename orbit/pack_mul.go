package orbit

func (p *Packed) WorkLen(width int) int {
	if p == nil || p.n == 0 || width < 1 || width > maxElements/max(p.m, p.n) {
		return 0
	}
	rows := p.n
	if p.bias != nil {
		rows += p.g
	}
	return rows * width
}

// Mul computes y=A*x modulo 2^64. Input and output may overlap.
// The caller allocates a disjoint work array of WorkLen(width) words.
func (p *Packed) Mul(y, x []int64, width int, work []int64) error {
	need := p.WorkLen(width)
	if need == 0 || len(y) != p.m*width || len(x) != p.n*width {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	buf := work[:len(x)]
	copy(buf, x)
	if width == 1 {
		for _, e := range p.send {
			if e.parent > 0 {
				buf[e.parent-1] += buf[e.child]
			} else {
				buf[-e.parent-1] -= buf[e.child]
			}
		}
	} else {
		for _, e := range p.send {
			v := buf[int(e.child)*width:][:width]
			if e.parent > 0 {
				d := buf[int(e.parent-1)*width:][:width]
				for i, q := range v {
					d[i] += q
				}
			} else {
				d := buf[int(-e.parent-1)*width:][:width]
				for i, q := range v {
					d[i] -= q
				}
			}
		}
	}
	if p.bias == nil {
		clear(y)
	} else {
		sum := work[len(x):need]
		clear(sum)
		p.bias.apply(sum, buf, width)
		if width == 1 {
			if p.g == 1 {
				b := sum[0]
				for i := range y {
					y[i] = b
				}
			} else {
				for i, r := range p.labels {
					y[i] = sum[r]
				}
			}
		} else {
			for i := range p.m {
				r := 0
				if p.g > 1 {
					r = int(p.labels[i])
				}
				copy(y[i*width:][:width], sum[r*width:][:width])
			}
		}
	}
	if p.data != nil {
		p.data.apply(y, buf, width)
	}
	return nil
}

func (t *entries[I, V]) apply(dst, x []int64, width int) {
	if width == 4 {
		t.four(dst, x)
		return
	}
	for lane := range width {
		var start, at int32
		if t.rows {
			for _, s := range t.spans {
				r := int(s.key)*width + lane
				v := dst[r]
				for _, id := range t.ids[start:s.plus] {
					v += x[int(id)*width+lane]
				}
				for _, id := range t.ids[s.plus:s.minus] {
					v -= x[int(id)*width+lane]
				}
				for _, id := range t.ids[s.minus:s.end] {
					v += int64(t.values[at]) * x[int(id)*width+lane]
					at++
				}
				dst[r] = v
				start = s.end
			}
		} else {
			for _, s := range t.spans {
				v := x[int(s.key)*width+lane]
				for _, id := range t.ids[start:s.plus] {
					dst[int(id)*width+lane] += v
				}
				for _, id := range t.ids[s.plus:s.minus] {
					dst[int(id)*width+lane] -= v
				}
				for _, id := range t.ids[s.minus:s.end] {
					dst[int(id)*width+lane] += int64(t.values[at]) * v
					at++
				}
				start = s.end
			}
		}
	}
}

// Reuse each index for a four-column tile. No temporary transpose is
// needed. Unit ranges have neither a coefficient read nor a multiply.
func (t *entries[I, V]) four(dst, x []int64) {
	var start, at int32
	if t.rows {
		for _, s := range t.spans {
			y := dst[int(s.key)*4:][:4]
			a, b, c, d := y[0], y[1], y[2], y[3]
			for _, id := range t.ids[start:s.plus] {
				u := x[int(id)*4:][:4]
				a += u[0]
				b += u[1]
				c += u[2]
				d += u[3]
			}
			for _, id := range t.ids[s.plus:s.minus] {
				u := x[int(id)*4:][:4]
				a -= u[0]
				b -= u[1]
				c -= u[2]
				d -= u[3]
			}
			for _, id := range t.ids[s.minus:s.end] {
				u := x[int(id)*4:][:4]
				v := int64(t.values[at])
				at++
				a += v * u[0]
				b += v * u[1]
				c += v * u[2]
				d += v * u[3]
			}
			y[0], y[1], y[2], y[3] = a, b, c, d
			start = s.end
		}
	} else {
		for _, s := range t.spans {
			u := x[int(s.key)*4:][:4]
			a, b, c, d := u[0], u[1], u[2], u[3]
			for _, id := range t.ids[start:s.plus] {
				y := dst[int(id)*4:][:4]
				y[0] += a
				y[1] += b
				y[2] += c
				y[3] += d
			}
			for _, id := range t.ids[s.plus:s.minus] {
				y := dst[int(id)*4:][:4]
				y[0] -= a
				y[1] -= b
				y[2] -= c
				y[3] -= d
			}
			for _, id := range t.ids[s.minus:s.end] {
				y := dst[int(id)*4:][:4]
				v := int64(t.values[at])
				at++
				y[0] += v * a
				y[1] += v * b
				y[2] += v * c
				y[3] += v * d
			}
			start = s.end
		}
	}
}
