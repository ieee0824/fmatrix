package factorgrid

func (c carryCode[T]) forward(p *MergeCarry, y, x []int64, n int, w []int64) {
	t := p.tape
	base := 1 + t.inputs
	if n == 1 {
		copy(w[1:base], x)
	} else {
		for i := range t.inputs {
			w[1+i] = x[i*n]
		}
	}
	for i, v := range t.products {
		w[base+i] = w[v.src] * t.constants[v.coefficient]
	}
	base += len(t.products)
	row := 0
	for _, r := range p.runs {
		if row < p.layout.Named {
			c.eval(r, w[base+row:], 1, w)
		} else {
			c.eval(r, y[(row-p.layout.Named)*n:], n, w)
		}
		row += r.count()
		c = c[r.indices():]
	}
}

// The two-term kernels decide both the shape and stride outside the
// row loop. For plain unshifted blocks use the existing Run kernels.
func (c carryCode[T]) eval(r carryRun, dst []int64, stride int, w []int64) {
	n, k := r.count(), r.arity()
	shape, step := r.form().shape(), r.form().step()
	if shape == carryPlain {
		if step == 0 {
			emitRuns([]tapeRun{{int32(n), int32(k)}}, []T(c), dst, stride, w)
			return
		}
		a := int(c[0])
		switch k {
		case 1:
			for i := range n {
				dst[i*stride] = w[a]
				a += step
			}
		case 2:
			b := int(c[1])
			for i := range n {
				dst[i*stride] = w[a] + w[b]
				a += step
				b += step
			}
		default:
			for i := range n {
				v := w[a]
				for j := 1; j < k; j++ {
					v += w[int(c[j])+i*step]
				}
				dst[i*stride] = v
				a += step
			}
		}
		return
	}
	a := w[int(c[0])]
	if k == 1 {
		for i := range n {
			dst[i*stride] = a
		}
		return
	}
	if k == 2 {
		if step == 0 {
			switch shape {
			case carryWalk:
				for i := range n {
					b := w[int(c[i+1])]
					dst[i*stride] = a + b
					a = b
				}
			case carryFan:
				for i := range n {
					dst[i*stride] = a + w[int(c[i+1])]
				}
			case carryOnly:
				for i := range n {
					a += w[int(c[i+1])]
				}
				dst[(n-1)*stride] = a
			case carryChain:
				for i := range n {
					a += w[int(c[i+1])]
					dst[i*stride] = a
				}
			}
		} else {
			b0 := int(c[1])
			switch shape {
			case carryWalk:
				for i := range n {
					b := w[b0]
					dst[i*stride] = a + b
					a = b
					b0 += step
				}
			case carryFan:
				for i := range n {
					dst[i*stride] = a + w[b0]
					b0 += step
				}
			case carryOnly:
				for range n {
					a += w[b0]
					b0 += step
				}
				dst[(n-1)*stride] = a
			case carryChain:
				for i := range n {
					a += w[b0]
					dst[i*stride] = a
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
		b := w[int(c[j])+i*step]
		v := a
		v += b
		for u := 1; u < k-1; u++ {
			v += w[int(c[j+u])+i*step]
		}
		if shape != carryOnly || i+1 == n {
			dst[i*stride] = v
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

func (c carryCode[T]) backward(p *MergeCarry, y, x []int64, n int, w []int64) {
	t := p.tape
	base := 1 + t.inputs
	clear(w[1:base])
	row := p.layout.Named + t.outputs
	end, mark := len(c), len(t.products)+p.layout.Reads
	for j := len(p.runs) - 1; j >= 0; j-- {
		r := p.runs[j]
		row -= r.count()
		end -= r.indices()
		if row < p.layout.Named {
			c[end:].scatter(r, w[(base+len(t.products)+row)*1:], 1, w, t, mark)
		} else {
			c[end:].scatter(r, x[(row-p.layout.Named)*n:], n, w, t, mark)
		}
		mark -= r.reads()
	}
	for i := len(t.products) - 1; i >= 0; i-- {
		e := t.products[i]
		v := w[base+i] * t.constants[e.coefficient]
		if t.first(i) {
			w[int(e.src)] = v
		} else {
			w[int(e.src)] += v
		}
	}
	if n == 1 {
		copy(y, w[1:base])
	} else {
		for i := range t.inputs {
			y[i*n] = w[1+i]
		}
	}
}

// mark is one past the final scatter in the expanded address stream.
// The compressed code may be much shorter than this bit sequence.
func (c carryCode[T]) scatter(r carryRun, src []int64, stride int, w []int64, t *MergeTape, mark int) {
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
	var hold int64
	for i := n - 1; i >= 0; i-- {
		var v int64
		if shape == carryOnly && i+1 < n {
			v = hold
		} else {
			v = src[i*stride]
			if shape == carryChain && i+1 < n {
				v += hold
			}
		}
		for j := width - 1; j >= 0; j-- {
			u := v
			if shape == carryWalk && j == 0 && i+1 < n {
				u += hold
			}
			id := int(c[seed+i*skip+j]) + i*step
			mark--
			if t.first(mark) {
				w[id] = u
			} else {
				w[id] += u
			}
		}
		if shape == carryFan && i+1 < n {
			hold += v
		} else {
			hold = v
		}
	}
	if seed != 0 {
		id := int(c[0])
		if t.first(mark - 1) {
			w[id] = hold
		} else {
			w[id] += hold
		}
	}
}
