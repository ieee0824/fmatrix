package factorgrid

type ringCursor struct{ left, right uint32 }
type ringSpan struct{ base, top, left, right uint32 }

func (p *MergeRings) span() ringSpan {
	return ringSpan{uint32(1 + p.inputs), uint32(p.WorkLen() - 1),
		uint32(p.layout.Left), uint32(p.layout.Right)}
}

// All IDs and ring lengths are below 2^31 by linearMax. With unsigned
// arithmetic (b-a)>>31 selects the right ring iff a>b. An empty ring
// never advances. No index bits or per-gate tags are reserved.
func (c *ringCursor) next(a, b uint32, s ringSpan) uint32 {
	r := (b - a) >> 31
	lo, hi := s.base+c.left, s.top-c.right
	c.left += 1 - r
	c.right += r
	c.left &= -((c.left - s.left) >> 31)
	c.right &= -((c.right - s.right) >> 31)
	return lo ^ ((lo ^ hi) & -r)
}

func (c *ringCursor) prev(a, b uint32, s ringSpan) uint32 {
	r := (b - a) >> 31
	c.left -= 1 - r
	c.right -= r
	c.left += s.left & -(c.left >> 31)
	c.right += s.right & -(c.right >> 31)
	lo, hi := s.base+c.left, s.top-c.right
	return lo ^ ((lo ^ hi) & -r)
}

// Mul computes y=A*x in row-major order modulo 2^64. The operands may
// coincide exactly. Provide at least WorkLen disjoint int64 words in w.
func (p *MergeRings) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false)
}

// MulTranspose computes y=A^T*x with the same storage contract as Mul.
func (p *MergeRings) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true)
}

func (p *MergeRings) apply(y, x []int64, width int, w []int64, tr bool) error {
	if p == nil || width < 1 || len(x) == 0 || len(y) == 0 {
		return ErrShape
	}
	back := tr != p.layout.ByRows
	m, n := p.outputs, p.inputs
	if back {
		m, n = n, m
	}
	if len(x)%width != 0 || len(x)/width != n || len(y)%width != 0 || len(y)/width != m ||
		(len(x) != len(y) && &x[0] == &y[0]) {
		return ErrShape
	}
	if len(w) < p.WorkLen() {
		return ErrWork
	}
	if p.layout.IndexBits == 16 {
		runRings(p, p.short, y, x, width, w, back)
	} else {
		runRings(p, p.long, y, x, width, w, back)
	}
	return nil
}

func runRings[T tapeIndex](p *MergeRings, refs []T, y, x []int64, width int, w []int64, back bool) {
	j := 0
	if len(w) >= 4*p.WorkLen() {
		for ; j <= width-4; j += 4 {
			if back {
				ringsBackward4(p, refs, y[j:], x[j:], width, w)
			} else {
				ringsForward4(p, refs, y[j:], x[j:], width, w)
			}
		}
	}
	for ; j < width; j++ {
		if back {
			ringsBackward(p, refs, y[j:], x[j:], width, w)
		} else {
			ringsForward(p, refs, y[j:], x[j:], width, w)
		}
	}
}

func ringsForward[T tapeIndex](p *MergeRings, refs []T, y, x []int64, width int, w []int64) {
	w[0] = 0
	for i := range p.inputs {
		w[i+1] = x[i*width]
	}
	start := 1 + p.inputs + p.layout.ProductOffset
	for i, v := range p.products {
		w[start+i] = w[v.src] * p.constants[v.coefficient]
	}
	span := p.span()
	var cursor ringCursor
	for i := range p.layout.Sums {
		a, b := uint32(refs[2*i]), uint32(refs[2*i+1])
		d := cursor.next(a, b, span)
		w[d] = w[a] + w[b]
	}
	for i, r := range refs[2*p.layout.Sums:] {
		y[i*width] = w[r]
	}
}

func (p *MergeRings) first(j int) bool {
	return p.last[uint(j)>>6]&(uint64(1)<<(uint(j)&63)) != 0
}

func (p *MergeRings) give(w []int64, j int, slot uint32, v int64) {
	if p.first(j) {
		w[slot] = v
	} else {
		w[slot] += v
	}
}

func ringsBackward[T tapeIndex](p *MergeRings, refs []T, y, x []int64, width int, w []int64) {
	clear(w[1 : 1+p.inputs])
	m, d := len(p.products), p.layout.Sums
	for i := p.outputs - 1; i >= 0; i-- {
		if r := refs[2*d+i]; r != 0 {
			p.give(w, m+2*d+i, uint32(r), x[i*width])
		}
	}
	span, cursor := p.span(), p.end
	for i := d - 1; i >= 0; i-- {
		a, b := uint32(refs[2*i]), uint32(refs[2*i+1])
		v := w[cursor.prev(a, b, span)]
		p.give(w, m+2*i+1, b, v)
		p.give(w, m+2*i, a, v)
	}
	start := 1 + p.inputs + p.layout.ProductOffset
	for i := m - 1; i >= 0; i-- {
		v := p.products[i]
		p.give(w, i, v.src, w[start+i]*p.constants[v.coefficient])
	}
	for i := range p.inputs {
		y[i*width] = w[i+1]
	}
}

func ringsForward4[T tapeIndex](p *MergeRings, refs []T, y, x []int64, width int, w []int64) {
	clear(w[:4])
	for i := range p.inputs {
		*panelAt(w, i+1) = *(*tapePanel)(x[i*width:])
	}
	start := 1 + p.inputs + p.layout.ProductOffset
	for i, v := range p.products {
		*panelAt(w, start+i) = panelAt(w, int(v.src)).scaled(p.constants[v.coefficient])
	}
	span := p.span()
	var cursor ringCursor
	for i := range p.layout.Sums {
		a, b := uint32(refs[2*i]), uint32(refs[2*i+1])
		d := cursor.next(a, b, span)
		u, v := panelAt(w, int(a)), panelAt(w, int(b))
		*panelAt(w, int(d)) = tapePanel{u[0] + v[0], u[1] + v[1], u[2] + v[2], u[3] + v[3]}
	}
	for i, r := range refs[2*p.layout.Sums:] {
		*(*tapePanel)(y[i*width:]) = *panelAt(w, int(r))
	}
}

func (p *MergeRings) give4(w []int64, j int, slot uint32, v tapePanel) {
	dst := panelAt(w, int(slot))
	if p.first(j) {
		*dst = v
	} else {
		dst.plus(&v)
	}
}

func ringsBackward4[T tapeIndex](p *MergeRings, refs []T, y, x []int64, width int, w []int64) {
	clear(w[4 : 4*(1+p.inputs)])
	m, d := len(p.products), p.layout.Sums
	for i := p.outputs - 1; i >= 0; i-- {
		if r := refs[2*d+i]; r != 0 {
			p.give4(w, m+2*d+i, uint32(r), *(*tapePanel)(x[i*width:]))
		}
	}
	span, cursor := p.span(), p.end
	for i := d - 1; i >= 0; i-- {
		a, b := uint32(refs[2*i]), uint32(refs[2*i+1])
		// Snapshot all lanes. Either source can alias the destination.
		v := *panelAt(w, int(cursor.prev(a, b, span)))
		p.give4(w, m+2*i+1, b, v)
		p.give4(w, m+2*i, a, v)
	}
	start := 1 + p.inputs + p.layout.ProductOffset
	for i := m - 1; i >= 0; i-- {
		v := p.products[i]
		p.give4(w, i, v.src, panelAt(w, start+i).scaled(p.constants[v.coefficient]))
	}
	for i := range p.inputs {
		*(*tapePanel)(y[i*width:]) = *panelAt(w, i+1)
	}
}
