package factorgrid

// Apply the restricted incidence matrix D or its transpose. D maps
// inputs on all weight-a subsets to sums for degrees lo through hi.
// In either direction the order-a side is touched just once. The
// transpose consumes the band and emits results in reverse order.
func (b degreeBand) apply(io *bandStream, work []int64, up bool) {
	if up {
		io.pos = len(io.data) / io.width
	} else {
		io.pos = 0
	}
	if b.hi == 0 {
		if up {
			for range b.order {
				io.put(work[0])
			}
		} else {
			x := io.pull()
			for i := 1; i < b.order; i++ {
				x += io.pull()
			}
			work[0] = x
		}
		return
	}
	if b.lo == b.weight {
		if up {
			for i := b.order - 1; i >= 0; i-- {
				io.put(work[i])
			}
		} else {
			for i := range b.order {
				work[i] = io.pull()
			}
		}
		return
	}
	w := b.walker(work, io)
	if up {
		w.cursor = b.order
	}
	w.run(up)
}

// Depth d fixes d maxima. f=a-d input points are left. Every
// node has one initial subset and (if f>1) one child for each new
// maximum j=f,...,g-1. The child's point count doubles as the
// parent's loop index. No recursive frames or stored run list.
func (w *bandWalk) run(up bool) {
	d, enter := 0, true
	for {
		f, g := w.weight-d, int(w.stack[d])
		if f == 1 {
			if up {
				w.lengths(1, 0)
				for range g {
					w.emit(d, f)
				}
			} else {
				s := w.take(1)
				for i := 1; i < g; i++ {
					s += w.take(1)
				}
				w.valuesBuf[w.offset[d]] = s
			}
		} else {
			if enter {
				if up {
					w.stack[d+1] = int64(g)
				} else {
					w.begin(d, f)
					w.stack[d+1] = int64(f)
				}
			} else {
				w.leave(d, f, int(w.stack[d+1]), up)
				if !up {
					w.stack[d+1]++
				}
			}
			j := int(w.stack[d+1])
			if up && j > f || !up && j < g {
				if up {
					j--
					w.stack[d+1]--
				}
				w.enterChild(d, f, j, up)
				d++
				enter = true
				continue
			}
			if up {
				w.lengths(f, min(f-1, w.hi))
				w.emit(d, f)
			}
		}
		if d == 0 {
			return
		}
		d--
		enter = false
	}
}

func (w *bandWalk) base(d, t int) int64 {
	if t == w.hi {
		return 0
	}
	return w.offset[d+t]
}

// A raw element also contributes to each active ancestor whose
// requested degree is its child's weight. Save a displacement
// from the cursor when entering the child, not a moving offset.
func (w *bandWalk) take(f int) int64 {
	x := w.io.pull()
	for t := f; t <= w.hi; t++ {
		i := int64(w.cursor) + w.route[t]
		if t == w.weight {
			w.valuesBuf[i] = x
		} else {
			w.valuesBuf[i] += x
		}
	}
	w.cursor++
	return x
}

// At a local start, all subsets of the initial f points receive
// one value. Below the root the top degree already belongs to an
// ancestor. Add into its live prefix instead of overwriting it.
func (w *bandWalk) begin(d, f int) {
	x := w.take(f)
	last := min(f-1, w.hi)
	w.lengths(f, last)
	for t := max(0, w.lo-d); t <= last; t++ {
		start := w.base(d, t)
		v := w.valuesBuf[start : start+w.row[t]]
		if d > 0 && t == w.hi {
			for j := range v {
				v[j] += x
			}
		} else {
			for j := range v {
				v[j] = x
			}
		}
	}
}

// Sum the local initial prefixes and the live ancestor contributions
// for one final output. The first term is assigned, not added to zero.
func (w *bandWalk) emit(d, f int) {
	w.cursor--
	lo := max(0, w.lo-d)
	a := w.valuesBuf[w.base(d, lo)]
	for t := lo; t <= min(f-1, w.hi); t++ {
		start := w.base(d, t)
		end := start + w.row[t]
		if t == lo {
			start++
		}
		for _, x := range w.valuesBuf[start:end] {
			a += x
		}
	}
	for t := f; t <= w.hi; t++ {
		a += w.valuesBuf[int64(w.cursor)+w.route[t]]
	}
	w.io.put(a)
}

// Child degree t normally lives in the newly opened interval of
// parent degree t+1. Only the degree immediately below a shared
// top has two live destinations. Give it private space by depth.
func (w *bandWalk) enterChild(d, f, j int, up bool) {
	w.lengths(j, min(f-1, w.hi))
	if t := f - 1; t <= w.hi {
		w.route[t] = w.base(d, t) - int64(w.cursor)
		if up {
			w.route[t] += w.row[t]
		}
	}
	lo := max(0, w.lo-d)
	for t := min(f-2, w.hi-1); t >= max(0, lo-1); t-- {
		p := &w.offset[d+t+1]
		if t+1 == w.hi {
			if d == 0 {
				*p = w.row[w.hi]
			} else {
				*p = w.spareAt[d+1]
			}
		} else {
			*p += w.row[t+1]
		}
		if !up || t < lo {
			continue
		}
		begin := w.base(d, t)
		src, dst := w.valuesBuf[begin:begin+w.row[t]], w.valuesBuf[*p:*p+w.row[t]]
		if t+1 == w.hi && d > 0 {
			at := w.row[w.hi]
			top := w.valuesBuf[at : at+w.row[t]]
			for i, a := range src {
				dst[i] = a + top[i]
			}
		} else {
			for i, a := range src {
				dst[i] += a
			}
		}
	}
}

// Restore low offsets first so that each merge sees the parent's
// prefix and the child's still-live interval. The transpose adds
// before descent and therefore only restores offsets on return.
func (w *bandWalk) leave(d, f, j int, up bool) {
	w.lengths(j, min(f-1, w.hi))
	lo := max(0, w.lo-d)
	for t := max(0, lo-1); t <= min(f-2, w.hi-1); t++ {
		at := w.offset[d+t+1]
		if t+1 < w.hi {
			w.offset[d+t+1] -= w.row[t+1]
		}
		if up || t < lo {
			continue
		}
		start := w.base(d, t)
		src, dst := w.valuesBuf[at:at+w.row[t]], w.valuesBuf[start:start+w.row[t]]
		for i, a := range src {
			dst[i] += a
		}
		if t+1 == w.hi && d > 0 {
			where := w.row[w.hi]
			top := w.valuesBuf[where : where+w.row[t]]
			for i, a := range src {
				top[i] += a
			}
		}
	}
}
