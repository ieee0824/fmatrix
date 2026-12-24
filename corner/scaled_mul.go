package corner

func low16(x uint32) uint32  { return uint32(int16(x)) }
func high16(x uint32) uint32 { return uint32(int32(x) >> 16) }

// Both lists are in descending order of their most recent change.
// For active-active pairs there are two products. When just one
// level is nonzero only one product is needed. Never visit a pair
// of two inactive levels.
func (p *ScaledSwitchPlan) hit(z []uint32, w []ScaledSlot, x *ScaledSlot, other int, native bool) {
	base, at := x.offset, x.at
	j := w[other].next
	if x.data == 0 {
		neg := -x.high
		if p.info.Packed {
			for ; w[j].at > at; j = w[j].next {
				y := &w[j]
				z[base+y.offset] += neg * low16(y.data)
			}
		} else {
			for ; w[j].at > at; j = w[j].next {
				y := &w[j]
				z[base+y.offset] += neg * y.data
			}
		}
		return
	}
	v := x.data
	if p.info.Packed {
		v = low16(v)
	}
	if w[j].at > at {
		switch {
		case nativeVisits && native && p.info.Packed:
			halfRun(&z[base], &w[0], j, at, x.data)
		case nativeVisits && native:
			scaleRun(&z[base], &w[0], j, at, v, -x.high)
		case p.info.Packed:
			neg := -high16(x.data)
			for ; w[j].at > at; j = w[j].next {
				y := &w[j]
				i := base + y.offset
				z[i] = z[i] + v*high16(y.data) + neg*low16(y.data)
			}
		default:
			neg := -x.high
			for ; w[j].at > at; j = w[j].next {
				y := &w[j]
				i := base + y.offset
				z[i] = z[i] + v*y.high + neg*y.data
			}
		}
	}
	for j = w[other+2].next; w[j].at > at; j = w[j].next {
		y := &w[j]
		z[base+y.offset] += v * y.high
	}
}

// Mul writes the exact signed product into row-major dst using work.
// It retains neither argument and performs no heap allocation.
func (p *ScaledSwitchPlan) Mul(dst []int64, work []ScaledSlot) error {
	return p.multiply(dst, work, true, true)
}

func (p *ScaledSwitchPlan) multiply(dst []int64, work []ScaledSlot, native, restoreNative bool) error {
	if p == nil || !fits(len(dst), p.m, p.n) || len(work) < p.WorkLen() {
		return ErrShape
	}
	if len(p.events) == 0 {
		clear(dst)
		return nil
	}
	w := work[:p.WorkLen()]
	clear(w)
	for i := range 4 {
		w[i].next, w[i].prev = i, i
	}
	for i := range p.m {
		w[i+4].offset = i * p.n
	}
	for j := range p.n {
		w[j+4+p.m].offset = j
	}
	z := upperWords(dst)
	clear(z)
	for i := range p.events {
		e := &p.events[i]
		id, value, high := e.id, e.data, uint32(0)
		if id < 0 {
			id, value, high = ^id, 0, e.data
		} else if !p.info.Packed {
			high = p.extra[i]
		}
		x := &w[id]
		head := 0
		if id >= p.m+4 {
			head = 1
		}
		if x.data|x.high != 0 {
			p.hit(z, w, x, head^1, native)
			w[x.prev].next, w[x.next].prev = x.next, x.prev
		}
		x.data, x.high, x.at = value, high, i+1
		if value|high != 0 {
			if value == 0 {
				head += 2
			}
			next := w[head].next
			x.prev, x.next = head, next
			w[head].next, w[next].prev = id, id
		}
	}
	switch {
	case nativeVisits && restoreNative && p.signedLift:
		p.liftRuns(dst, z)
	case nativeVisits && restoreNative && p.shifts == nil && p.info.TimeShift == 0 && p.mask == ^uint32(0):
		liftRuns(dst, z, p.n, p.bias)
	default:
		p.restore(dst, z)
	}
	return nil
}
