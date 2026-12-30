package factorgrid

// MulInPlace overwrites x with A*x modulo 2^64. The operand is row-major
// with p.Rows() rows and width columns. Use WorkLen disjoint words.
func (p *MergeBorrow) MulInPlace(x []int64, width int, w []int64) error {
	return p.apply(x, x, width, w, false)
}

// MulTransposeInPlace overwrites x with A^T*x, with the same contract.
func (p *MergeBorrow) MulTransposeInPlace(x []int64, width int, w []int64) error {
	return p.apply(x, x, width, w, true)
}

// Mul is the two-slice form of MulInPlace. If the operands are disjoint,
// it first copies x into y. Exact aliasing needs no such copy.
func (p *MergeBorrow) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false)
}

// MulTranspose is the two-slice form of MulTransposeInPlace.
func (p *MergeBorrow) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true)
}

func (p *MergeBorrow) apply(y, x []int64, width int, w []int64, tr bool) error {
	if p == nil || p.n == 0 || width < 1 || len(x) != len(y) || len(x)%width != 0 || len(x)/width != p.n {
		return ErrShape
	}
	if len(w) < p.work {
		return ErrWork
	}
	if &x[0] != &y[0] {
		copy(y, x)
	}
	for j := range width {
		z := borrowPool{y[j:], w[:p.work], width, p.work + p.n}
		if p.reverse != tr {
			p.backward(z)
		} else {
			p.forward(z)
		}
	}
	return nil
}

// The logical pool is [external words, operand cells in reverse order].
// Live values grow from the bottom, suspended sums from the top. Every
// output permanently retires one slot from the top in the forward pass.
type borrowPool struct {
	lane, work    []int64
	stride, total int
}

func (z borrowPool) slot(k int) *int64 {
	if k < len(z.work) {
		return &z.work[k]
	}
	return &z.lane[(z.total-1-k)*z.stride]
}

func (p *MergeBorrow) forward(z borrowPool) {
	for _, m := range p.moves {
		*z.slot(int(m.to)) = z.lane[int(m.from)*z.stride]
	}
	end, top, product := p.layout.Active, z.total, 0
	var acc int64
	pending := false
	for _, op := range p.code {
		switch op &^ borrowAdd {
		case borrowOut:
			if op == borrowZero {
				acc = 0
			}
			top--
			*z.slot(top) = acc
			pending = false
			continue
		case borrowSave:
			// Read the suspended parent before publishing the child.
			v := acc
			if op&borrowAdd != 0 {
				acc += *z.slot(top)
				top++
			}
			*z.slot(end) = v
			end++
			continue
		}
		k := int(op & borrowSlot)
		v := *z.slot(k)
		if op&borrowLast != 0 {
			end--
			if k != end {
				*z.slot(k) = *z.slot(end)
			}
		}
		if op&borrowScale != 0 {
			v *= p.constants[p.coeff[product]]
			product++
			if op&borrowKeep != 0 {
				*z.slot(end) = v
				end++
			}
		}
		if op&borrowAdd != 0 {
			acc += v
		} else {
			if pending {
				top--
				*z.slot(top) = acc
			}
			acc, pending = v, true
		}
	}
}

func (p *MergeBorrow) backward(z borrowPool) {
	end, top, limit, product := 0, p.work, p.work, len(p.coeff)
	var acc int64
	for i := len(p.code) - 1; i >= 0; i-- {
		op := p.code[i]
		switch op &^ borrowAdd {
		case borrowOut:
			if op != borrowZero {
				acc = *z.slot(top)
			}
			top++
			limit++
			continue
		case borrowSave:
			end--
			v := *z.slot(end)
			if op&borrowAdd != 0 {
				top--
				*z.slot(top) = acc
			}
			acc += v
			continue
		}
		v := acc
		if op&borrowAdd == 0 && top < limit {
			acc = *z.slot(top)
			top++
		}
		if op&borrowScale != 0 {
			if op&borrowKeep != 0 {
				end--
				v += *z.slot(end)
			}
			product--
			v *= p.constants[p.coeff[product]]
		}
		k := int(op & borrowSlot)
		if op&borrowLast != 0 {
			if k != end {
				*z.slot(end) = *z.slot(k)
			}
			*z.slot(k) = v
			end++
		} else {
			*z.slot(k) += v
		}
	}
	// The dense live prefix contains the active input adjoints. Clear
	// only physical cells outside that prefix, undo the initial copies,
	// then clear their temporary targets if they were operand cells.
	for i := range min(p.n, z.total-p.layout.Active) {
		z.lane[i*z.stride] = 0
	}
	for _, m := range p.moves {
		k := int(m.to)
		z.lane[int(m.from)*z.stride] = *z.slot(k)
		if k >= p.work {
			*z.slot(k) = 0
		}
	}
}
