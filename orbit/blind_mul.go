package orbit

// WorkLen returns an int64 element count, or zero for an unsupported
// width. The compressed program keeps both raw and accumulated RHSs.
func (p *BlindPlan) WorkLen(width int) int {
	if p == nil || p.m <= 0 || p.n <= 0 || width < 1 || width > maxElements/max(p.m, p.n) {
		return 0
	}
	if p.stat.Dense {
		return p.n * width
	}
	return 2*p.n*width + len(p.groups)
}

// Mul computes y=A*x modulo 2^64. The two matrices are row major
// with width columns and may overlap. Work must be disjoint from both.
// All checks precede the first write. No per-call allocation is needed.
func (p *BlindPlan) Mul(y, x []int64, width int, work []int64) error {
	need := p.WorkLen(width)
	if need == 0 || len(x) != p.n*width || len(y) != p.m*width {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	if p.stat.Dense {
		buf := work[:len(x)]
		copy(buf, x)
		clear(y)
		for i := range p.m {
			dst := y[i*width:][:width]
			for t, c := range p.dense[i*p.n:][:p.n] {
				for j, v := range buf[t*width:][:width] {
					dst[j] += c * v
				}
			}
		}
		return nil
	}
	n := p.n
	for j := range width {
		raw := work[(2*j+1)*n:][:n]
		for t, col := range p.order {
			if col > 0 {
				raw[t] = x[(int(col)-1)*width+j]
			} else {
				raw[t] = -x[(-int(col)-1)*width+j]
			}
		}
	}
	sum := work[2*n*width : need]
	for j := range width {
		v := work[j*2*n:][:2*n]
		v[n-1] = v[2*n-1]
		for t := n - 2; t >= 0; t-- {
			v[t] = v[t+n] + v[t+1]
		}
		p.vectorBlind(y[j:], width, v, sum)
	}
	return nil
}

func (p *BlindPlan) vectorBlind(y []int64, stride int, v, sum []int64) {
	var step int64
	if p.stat.Polynomial {
		// T=sum_{t>=1} S_t and H=sum_{t>=2} (t-1)S_t.
		t, h := v[p.n-1], v[p.n-1]
		for j := p.n - 2; j > 1; j-- {
			t += v[j]
			h += t
		}
		t += v[1]
		sum[0] = p.a * t
		delta := p.b * (t + 2*h)
		if p.stat.Progression {
			step = p.step * v[0]
			sum[0] += p.initial * v[0]
			delta += int64(p.groups[0].end) * step
		}
		for j := 1; j < len(sum); j++ {
			sum[j] = sum[j-1] + delta
		}
	} else {
		var a, b int64
		for j, c := range p.coeff {
			a += c.a * v[j+1]
			b += c.b * v[j+1]
		}
		for j, g := range p.groups {
			sum[j] = a + g.u*b
		}
	}
	p.blindUpdate(sum, 1, v, 0, p.groupEnd)
	start := 0
	for j, g := range p.groups {
		rows := p.rows[start:int(g.end)]
		if p.stat.Progression {
			z := sum[j]
			y[int(rows[0])*stride] = z
			for _, id := range rows[1:] {
				z += step
				y[int(id)*stride] = z
			}
		} else {
			for _, id := range rows {
				y[int(id)*stride] = sum[j] + p.first[id]*v[0]
			}
		}
		start = int(g.end)
	}
	p.blindUpdate(y, stride, v, p.groupEnd, len(p.blocks))
	for i, neg := range p.neg {
		if neg {
			y[i*stride] = -y[i*stride]
		}
	}
}

func (p *BlindPlan) blindUpdate(dst []int64, stride int, v []int64, start, end int) {
	at := 0
	if start > 0 {
		at = int(p.blocks[start-1].end)
	}
	for _, b := range p.blocks[start:end] {
		id := p.refs[at]
		var sum int64
		if id > 0 {
			sum = v[id-1]
		} else {
			sum = -v[-id-1]
		}
		at++
		for ; at < int(b.end); at++ {
			id = p.refs[at]
			if id > 0 {
				sum += v[id-1]
			} else {
				sum -= v[-id-1]
			}
		}
		if b.mult != 1 {
			sum *= b.mult
		}
		dst[int(b.dst)*stride] += sum
	}
}
