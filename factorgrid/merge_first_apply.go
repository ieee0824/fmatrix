package factorgrid

// Mul computes y=A*x modulo 2^64, with a disjoint WorkLen-word
// workspace. The two operands may coincide exactly.
func (p *MergeFirst) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false, false)
}

// MulTranspose applies the transpose with the same storage requirements.
func (p *MergeFirst) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true, false)
}

// MulDirect evaluates the same map using DirectWorkLen words. All three
// arrays must be mutually disjoint. No input staging is necessary.
func (p *MergeFirst) MulDirect(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false, true)
}

// MulTransposeDirect applies the transpose with disjoint arrays.
func (p *MergeFirst) MulTransposeDirect(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true, true)
}

func (p *MergeFirst) apply(y, x []int64, n int, w []int64, tr, direct bool) error {
	if p == nil || n < 1 || len(x) == 0 || len(y) == 0 {
		return ErrShape
	}
	m, k := p.outputs, p.inputs
	rev := tr != p.reverse
	if rev {
		m, k = k, m
	}
	if len(x)%n != 0 || len(x)/n != k || len(y)%n != 0 || len(y)/n != m ||
		((direct || len(x) != len(y)) && &x[0] == &y[0]) {
		return ErrShape
	}
	size := p.WorkLen()
	if direct {
		size = p.DirectWorkLen()
	}
	if len(w) < size {
		return ErrWork
	}
	temp := w[:p.DirectWorkLen()]
	for j := range n {
		if direct {
			if rev {
				p.backward(y[j:], x[j:], n, n, temp)
			} else {
				p.forward(y[j:], x[j:], n, n, temp)
			}
			continue
		}
		buf := w[p.DirectWorkLen():size]
		if rev {
			p.backward(buf, x[j:], 1, n, temp)
			for i, v := range buf {
				y[i*n+j] = v
			}
		} else {
			for i := range buf {
				buf[i] = x[i*n+j]
			}
			p.forward(y[j:], buf, n, 1, temp)
		}
	}
	return nil
}

// The live region grows up from index zero, the pending sums down
// from the other end. A final read closes its hole with the tail.
func (p *MergeFirst) forward(y, x []int64, n, stride int, w []int64) {
	end, top, j, row, product := 0, len(w), 0, 0, 0
	var acc int64
	pending := false
	aw, rw := p.layout.AtomBytes, p.layout.ReuseBytes
	for i := range p.layout.Actions {
		c := p.op(i)
		var v int64
		switch c & 7 {
		case firstOut:
			if c == firstZero {
				acc = 0
			}
			y[p.physical(row)*n] = acc
			pending = false
			row++
			continue
		case firstSave:
			// When the parent is pending its slot may be precisely the
			// new saved slot. Read it before writing the child's value.
			v = acc
			if c&firstAdd != 0 {
				acc += w[top]
				top++
			}
			w[end] = v
			end++
			continue
		case firstAtom, firstAssign:
			v = x[p.index(j, aw)*stride]
			j += aw
		case firstScale:
			a := p.products[product]
			product++
			v = x[int((a.src&linearIndex)-1)*stride] * p.constants[a.coefficient]
			if a.src&linearProduct != 0 {
				w[end] = v
				end++
			}
		case firstTail:
			end--
			v = w[end]
		case firstLast:
			k := p.index(j, rw)
			j += rw
			v = w[k]
			end--
			w[k] = w[end]
		case firstRead:
			v = w[p.index(j, rw)]
			j += rw
		}
		if c&firstAdd != 0 {
			acc += v
		} else {
			if pending {
				top--
				w[top] = acc
			}
			acc = v
			pending = true
		}
	}
}

// Reverse each local map. For a fused addition the same adjoint is
// also needed by the preceding sibling. A last use reconstructs the
// pre-swap table, and a save retrieves the other consumers' total.
func (p *MergeFirst) backward(y, x []int64, stride, n int, w []int64) {
	for i := range p.inputs {
		y[i*stride] = 0
	}
	end, top, j, row, product := 0, len(w), len(p.ids), p.outputs, len(p.products)
	var acc int64
	aw, rw := p.layout.AtomBytes, p.layout.ReuseBytes
	for i := p.layout.Actions - 1; i >= 0; i-- {
		c := p.op(i)
		if c == firstZero {
			row--
			continue
		}
		if c == firstOut {
			row--
			acc = x[p.physical(row)*n]
			continue
		}
		if c&7 == firstSave {
			end--
			v := w[end]
			if c&firstAdd != 0 {
				top--
				w[top] = acc
			}
			acc += v
			continue
		}
		v := acc
		if c&firstAdd == 0 && top < len(w) {
			acc = w[top]
			top++
		}
		switch c & 7 {
		case firstAtom:
			j -= aw
			y[p.index(j, aw)*stride] += v
		case firstAssign:
			j -= aw
			y[p.index(j, aw)*stride] = v
		case firstScale:
			product--
			a := p.products[product]
			if a.src&linearProduct != 0 {
				end--
				v += w[end]
			}
			v *= p.constants[a.coefficient]
			k := int((a.src&linearIndex)-1) * stride
			if a.src&linearLast != 0 {
				y[k] = v
			} else {
				y[k] += v
			}
		case firstTail:
			w[end] = v
			end++
		case firstLast:
			j -= rw
			k := p.index(j, rw)
			w[end] = w[k]
			end++
			w[k] = v
		case firstRead:
			j -= rw
			w[p.index(j, rw)] += v
		}
	}
}
