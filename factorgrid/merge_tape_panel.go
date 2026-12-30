package factorgrid

// One code stream, four adjacent right-hand sides. Addresses are widened
// before forming the panel offset, including when indices are uint16.
type tapePanel [4]int64

func panelAt(w []int64, i int) *tapePanel { return (*tapePanel)(w[i*4:]) }
func (v *tapePanel) plus(x *tapePanel) {
	v[0] += x[0]
	v[1] += x[1]
	v[2] += x[2]
	v[3] += x[3]
}
func (v *tapePanel) scaled(c int64) tapePanel {
	return tapePanel{v[0] * c, v[1] * c, v[2] * c, v[3] * c}
}

func (l tapeLists[T]) forward4(p *MergeTape, y, x []int64, n int, w []int64) {
	clear(w[:4])
	for i := range p.inputs {
		*panelAt(w, 1+i) = *(*tapePanel)(x[i*n:])
	}
	start := 1 + p.inputs
	for i, v := range p.products {
		*panelAt(w, start+i) = panelAt(w, int(v.src)).scaled(p.constants[v.coefficient])
	}
	start += len(p.products)
	refs := l.refs
	named := p.layout.Named
	if len(l.lengths) == 0 {
		if len(p.groups) > 0 {
			j := applyStages4(p.groups, refs, named, start, w)
			emitRuns4(p.runs, refs[j:], y, n, w)
			return
		}
		for i := range named {
			a := panelAt(w, int(refs[2*i]))
			b := panelAt(w, int(refs[2*i+1]))
			*panelAt(w, start+i) = tapePanel{a[0] + b[0], a[1] + b[1], a[2] + b[2], a[3] + b[3]}
		}
		if len(p.runs) > 0 {
			emitRuns4(p.runs, refs[2*named:], y, n, w)
			return
		}
		for i, r := range refs[2*named:] {
			*(*tapePanel)(y[i*n:]) = *panelAt(w, int(r))
		}
		return
	}
	j := 0
	for i, count := range l.lengths {
		end := j + int(count)
		var v tapePanel
		if j < end {
			v = *panelAt(w, int(refs[j]))
			j++
			for ; j < end; j++ {
				v.plus(panelAt(w, int(refs[j])))
			}
		}
		if i < named {
			*panelAt(w, start+i) = v
		} else {
			*(*tapePanel)(y[(i-named)*n:]) = v
		}
	}
}

func (l tapeLists[T]) backward4(p *MergeTape, y, x []int64, n int, w []int64) {
	base := 1 + p.inputs
	clear(w[4 : 4*base])
	products := len(p.products)
	named := p.layout.Named
	j := len(l.refs)
	run := len(p.runs) - 1
	group := len(p.groups) - 1
	for i := named + p.outputs - 1; i >= 0; i-- {
		var v *tapePanel
		count := 2
		if i >= named {
			v = (*tapePanel)(x[(i-named)*n:])
			count = 1
		} else {
			v = panelAt(w, base+products+i)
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
				a := panelAt(w, int(r))
				if p.first(products + j) {
					*a = *v
				} else {
					a.plus(v)
				}
			}
		}
	}
	for i := products - 1; i >= 0; i-- {
		c := p.products[i]
		v := panelAt(w, base+i).scaled(p.constants[c.coefficient])
		u := panelAt(w, int(c.src))
		if p.first(i) {
			*u = v
		} else {
			u.plus(&v)
		}
	}
	for i := range p.inputs {
		*(*tapePanel)(y[i*n:]) = *panelAt(w, 1+i)
	}
}
