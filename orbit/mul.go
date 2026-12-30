package orbit

func (p *Plan) workspaceRows() int {
	if p.stat.Offsets == 0 {
		return p.n
	}
	return p.n + p.g
}

// WorkLen returns the required number of int64 elements, or zero
// for an unsupported width.
func (p *Plan) WorkLen(width int) int {
	if p == nil || p.n == 0 || width < 1 || width > maxElements/max(p.n, p.m) {
		return 0
	}
	return p.workspaceRows() * width
}

// Mul computes y=A*x, x and y row-major with the same width.
// The input and output may overlap. Work must be disjoint from both.
// All shape and workspace checks precede the first write.
func (p *Plan) Mul(y, x []int64, width int, work []int64) error {
	need := p.WorkLen(width)
	if need == 0 || len(y) != p.m*width || len(x) != p.n*width {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	buf := work[:len(x)]
	copy(buf, x)
	sum := work[len(x):need]
	clear(sum)
	if width == 1 {
		p.vector(y, buf, sum)
		return nil
	}
	// Accumulate signed subtree totals while adding their group
	// contributions. These totals stay available in buf for all
	// subsequent residual terms.
	for i, e := range p.links {
		v := buf[int(e.column)*width:][:width]
		if e.parent > 0 {
			dst := buf[(int(e.parent)-1)*width:][:width]
			for j, a := range v {
				dst[j] += a
			}
		} else if e.parent < 0 {
			dst := buf[(-int(e.parent)-1)*width:][:width]
			for j, a := range v {
				dst[j] -= a
			}
		}
		if len(sum) != 0 {
			var start int32
			if i > 0 {
				start = p.links[i-1].end
			}
			for t := start; t < e.biasEnd; t++ {
				dst := sum[int(p.row[t])*width:][:width]
				c := p.coef[t]
				for j, a := range v {
					dst[j] += c * a
				}
			}
		}
	}
	// Initializing from the group totals saves a clearing pass and
	// m extra additions per column when shifts are present.
	if len(sum) != 0 {
		for i := range p.m {
			g := 0
			if p.g > 1 {
				g = int(p.labels[i])
			}
			copy(y[i*width:][:width], sum[g*width:][:width])
		}
	} else {
		clear(y)
	}
	for _, e := range p.links {
		v := buf[int(e.column)*width:][:width]
		for t := e.biasEnd; t < e.end; t++ {
			dst := y[int(p.row[t])*width:][:width]
			c := p.coef[t]
			for j, a := range v {
				dst[j] += c * a
			}
		}
	}
	return nil
}

func (p *Plan) vector(y, buf, sum []int64) {
	var start int32
	for _, e := range p.links {
		v := buf[e.column]
		if e.parent > 0 {
			buf[e.parent-1] += v
		} else if e.parent < 0 {
			buf[-e.parent-1] -= v
		}
		for t := start; t < e.biasEnd; t++ {
			sum[p.row[t]] += v * p.coef[t]
		}
		start = e.end
	}
	if len(sum) == 0 {
		clear(y)
	} else if p.g == 1 {
		t := sum[0]
		for j := range y {
			y[j] = t
		}
	} else {
		for i, g := range p.labels {
			y[i] = sum[g]
		}
	}
	for _, e := range p.links {
		v := buf[e.column]
		for t := e.biasEnd; t < e.end; t++ {
			y[p.row[t]] += v * p.coef[t]
		}
	}
}
