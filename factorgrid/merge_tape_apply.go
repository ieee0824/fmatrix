package factorgrid

// Mul computes y=A*x in row-major order, modulo 2^64. The operands may
// coincide exactly. Supply at least WorkLen disjoint int64 words.
func (p *MergeTape) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false)
}

// MulTranspose computes y=A^T*x with the same storage contract as Mul.
func (p *MergeTape) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true)
}

func (p *MergeTape) apply(y, x []int64, width int, w []int64, tr bool) error {
	if p == nil || width < 1 || len(y) == 0 || len(x) == 0 {
		return ErrShape
	}
	m, n := p.outputs, p.inputs
	backwards := p.reverse != tr
	if backwards {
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
		p.short.run(p, y, x, width, w, backwards)
	} else {
		p.long.run(p, y, x, width, w, backwards)
	}
	return nil
}

func (l tapeLists[T]) run(p *MergeTape, y, x []int64, width int, w []int64, backwards bool) {
	j := 0
	if len(w) >= 4*p.WorkLen() {
		for ; j <= width-4; j += 4 {
			if backwards {
				l.backward4(p, y[j:], x[j:], width, w)
			} else {
				l.forward4(p, y[j:], x[j:], width, w)
			}
		}
	}
	for ; j < width; j++ {
		if backwards {
			l.backward(p, y[j:], x[j:], width, w)
		} else {
			l.forward(p, y[j:], x[j:], width, w)
		}
	}
}

func (l tapeLists[T]) forward(p *MergeTape, y, x []int64, n int, w []int64) {
	w[0] = 0
	for i := range p.inputs {
		w[1+i] = x[i*n]
	}
	start := 1 + p.inputs
	for i, v := range p.products {
		w[start+i] = w[v.src] * p.constants[v.coefficient]
	}
	start += len(p.products)
	refs := l.refs
	named := p.layout.Named
	if len(l.lengths) == 0 {
		if len(p.groups) > 0 {
			j := applyStages(p.groups, refs, named, start, w)
			emitRuns(p.runs, refs[j:], y, n, w)
			return
		}
		for i := range named {
			w[start+i] = w[refs[2*i]] + w[refs[2*i+1]]
		}
		if len(p.runs) > 0 {
			emitRuns(p.runs, refs[2*named:], y, n, w)
			return
		}
		for i, r := range refs[2*named:] {
			y[i*n] = w[r]
		}
		return
	}
	j := 0
	for i, count := range l.lengths {
		end := j + int(count)
		var v int64
		if j < end {
			v = w[refs[j]]
			j++
			for ; j < end; j++ {
				v += w[refs[j]]
			}
		}
		if i < named {
			w[start+i] = v
		} else {
			y[(i-named)*n] = v
		}
	}
}

func (p *MergeTape) first(i int) bool {
	return p.last[uint(i)>>6]&(uint64(1)<<(uint(i)&63)) != 0
}

func (l tapeLists[T]) backward(p *MergeTape, y, x []int64, n int, w []int64) {
	clear(w[1 : 1+p.inputs]) // includes inputs absent from the program
	base := 1 + p.inputs
	products := len(p.products)
	named := p.layout.Named
	j := len(l.refs)
	run := len(p.runs) - 1
	group := len(p.groups) - 1
	for i := named + p.outputs - 1; i >= 0; i-- {
		var v int64
		count := 2
		if i >= named {
			v = x[(i-named)*n]
			count = 1
		} else {
			v = w[base+products+i]
		}
		if len(l.lengths) != 0 {
			count = int(l.lengths[i])
		}
		if i >= named && run >= 0 {
			for run > 0 && i-named < int(p.runs[run-1].end) {
				run--
			}
			count = int(p.runs[run].arity)
		} else if i < named && group >= 0 {
			for group >= 0 && i < int(p.groups[group].first) {
				group--
			}
			if group >= 0 && i < int(p.groups[group].end) {
				count = int(p.groups[group].arity)
			}
		}
		for range count {
			j--
			r := l.refs[j]
			if r != 0 {
				if p.first(products + j) {
					w[r] = v
				} else {
					w[r] += v
				}
			}
		}
	}
	for i := products - 1; i >= 0; i-- {
		c := p.products[i]
		v := w[base+i] * p.constants[c.coefficient]
		if p.first(i) {
			w[c.src] = v
		} else {
			w[c.src] += v
		}
	}
	for i := range p.inputs {
		y[i*n] = w[1+i]
	}
}
