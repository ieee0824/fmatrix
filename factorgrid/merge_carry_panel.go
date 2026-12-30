package factorgrid

func (c carryCode[T]) forward4(p *MergeCarry, y, x []int64, n int, w []int64) {
	t := p.tape
	base := 1 + t.inputs
	if n == 4 {
		copy(w[4:4*base], x)
	} else {
		for i := range t.inputs {
			*panelAt(w, 1+i) = *(*tapePanel)(x[i*n:])
		}
	}
	for i, v := range t.products {
		*panelAt(w, base+i) = panelAt(w, int(v.src)).scaled(t.constants[v.coefficient])
	}
	base += len(t.products)
	row := 0
	for _, r := range p.runs {
		if row < p.layout.Named {
			c.eval4(r, w[(base+row)*4:], 4, w)
		} else {
			c.eval4(r, y[(row-p.layout.Named)*n:], n, w)
		}
		row += r.count()
		c = c[r.indices():]
	}
}

// The two-term kernels decide both the shape and stride outside the
// row loop. For plain unshifted blocks use the existing Run kernels.
func (c carryCode[T]) eval4(r carryRun, dst []int64, stride int, w []int64) {
	n, k := r.count(), r.arity()
	shape, step := r.form().shape(), r.form().step()
	if shape == carryPlain {
		if step == 0 {
			emitRuns4([]tapeRun{{int32(n), int32(k)}}, []T(c), dst, stride, w)
			return
		}
		a := int(c[0])
		switch k {
		case 1:
			for i := range n {
				*(*tapePanel)(dst[i*stride:]) = *panelAt(w, a)
				a += step
			}
		case 2:
			b := int(c[1])
			for i := range n {
				v := *panelAt(w, a)
				v.plus(panelAt(w, b))
				*(*tapePanel)(dst[i*stride:]) = v
				a += step
				b += step
			}
		default:
			for i := range n {
				v := *panelAt(w, a)
				for j := 1; j < k; j++ {
					v.plus(panelAt(w, int(c[j])+i*step))
				}
				*(*tapePanel)(dst[i*stride:]) = v
				a += step
			}
		}
		return
	}
	a := *panelAt(w, int(c[0]))
	if k == 1 {
		for i := range n {
			*(*tapePanel)(dst[i*stride:]) = a
		}
		return
	}
	if k == 2 {
		if step == 0 {
			switch shape {
			case carryWalk:
				for i := range n {
					b := *panelAt(w, int(c[i+1]))
					v := a
					v.plus(&b)
					*(*tapePanel)(dst[i*stride:]) = v
					a = b
				}
			case carryFan:
				for i := range n {
					v := a
					v.plus(panelAt(w, int(c[i+1])))
					*(*tapePanel)(dst[i*stride:]) = v
				}
			case carryOnly:
				for i := range n {
					a.plus(panelAt(w, int(c[i+1])))
				}
				*(*tapePanel)(dst[(n-1)*stride:]) = a
			case carryChain:
				for i := range n {
					a.plus(panelAt(w, int(c[i+1])))
					*(*tapePanel)(dst[i*stride:]) = a
				}
			}
		} else {
			b0 := int(c[1])
			switch shape {
			case carryWalk:
				for i := range n {
					b := *panelAt(w, b0)
					v := a
					v.plus(&b)
					*(*tapePanel)(dst[i*stride:]) = v
					a = b
					b0 += step
				}
			case carryFan:
				for i := range n {
					v := a
					v.plus(panelAt(w, b0))
					*(*tapePanel)(dst[i*stride:]) = v
					b0 += step
				}
			case carryOnly:
				for range n {
					a.plus(panelAt(w, b0))
					b0 += step
				}
				*(*tapePanel)(dst[(n-1)*stride:]) = a
			case carryChain:
				for i := range n {
					a.plus(panelAt(w, b0))
					*(*tapePanel)(dst[i*stride:]) = a
					b0 += step
				}
			}
		}
		return
	}
	j, skip := 1, k-1
	if step != 0 {
		skip = 0
	}
	for i := range n {
		b := *panelAt(w, int(c[j])+i*step)
		v := a
		v.plus(&b)
		for u := 1; u < k-1; u++ {
			v.plus(panelAt(w, int(c[j+u])+i*step))
		}
		if shape != carryOnly || i+1 == n {
			*(*tapePanel)(dst[i*stride:]) = v
		}
		switch shape {
		case carryWalk:
			a = b
		case carryOnly, carryChain:
			a = v
		}
		j += skip
	}
}

func (c carryCode[T]) backward4(p *MergeCarry, y, x []int64, n int, w []int64) {
	t := p.tape
	base := 1 + t.inputs
	clear(w[4 : 4*base])
	row := p.layout.Named + t.outputs
	end, mark := len(c), len(t.products)+p.layout.Reads
	for j := len(p.runs) - 1; j >= 0; j-- {
		r := p.runs[j]
		row -= r.count()
		end -= r.indices()
		if row < p.layout.Named {
			c[end:].scatter4(r, w[(base+len(t.products)+row)*4:], 4, w, t, mark)
		} else {
			c[end:].scatter4(r, x[(row-p.layout.Named)*n:], n, w, t, mark)
		}
		mark -= r.reads()
	}
	for i := len(t.products) - 1; i >= 0; i-- {
		e := t.products[i]
		v := panelAt(w, base+i).scaled(t.constants[e.coefficient])
		if t.first(i) {
			*panelAt(w, int(e.src)) = v
		} else {
			panelAt(w, int(e.src)).plus(&v)
		}
	}
	if n == 4 {
		copy(y, w[4:4*base])
	} else {
		for i := range t.inputs {
			*(*tapePanel)(y[i*n:]) = *panelAt(w, 1+i)
		}
	}
}

// mark is one past the final scatter in the expanded address stream.
// The compressed code may be much shorter than this bit sequence.
func (c carryCode[T]) scatter4(r carryRun, src []int64, stride int, w []int64, t *MergeTape, mark int) {
	n, k := r.count(), r.arity()
	if k == 0 {
		return
	}
	shape, step := r.form().shape(), r.form().step()
	seed := 0
	if shape != carryPlain {
		seed = 1
	}
	width := k - seed
	skip := width
	if step != 0 {
		skip = 0
	}
	var hold tapePanel
	for i := n - 1; i >= 0; i-- {
		var v tapePanel
		if shape == carryOnly && i+1 < n {
			v = hold
		} else {
			v = *(*tapePanel)(src[i*stride:])
			if shape == carryChain && i+1 < n {
				v.plus(&hold)
			}
		}
		for j := width - 1; j >= 0; j-- {
			u := v
			if shape == carryWalk && j == 0 && i+1 < n {
				u.plus(&hold)
			}
			id := int(c[seed+i*skip+j]) + i*step
			mark--
			if t.first(mark) {
				*panelAt(w, id) = u
			} else {
				panelAt(w, id).plus(&u)
			}
		}
		if shape == carryFan && i+1 < n {
			hold.plus(&v)
		} else {
			hold = v
		}
	}
	if seed != 0 {
		id := int(c[0])
		if t.first(mark - 1) {
			*panelAt(w, id) = hold
		} else {
			panelAt(w, id).plus(&hold)
		}
	}
}
