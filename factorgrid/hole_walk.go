package factorgrid

import "math/bits"

type holeWalk struct {
	holeLayout
	io                                *bandStream
	buf, stack, off, free, row, route []int64
	cursor                            int
	up                                bool
}

// apply does not clear its scratch. Set preserve when planning if up
// must leave the first values words of work unchanged. Both directions
// may use the same plan and scratch, even after arbitrary scratch writes.
func (p holeLayout) apply(io *bandStream, work []int64, up bool) {
	io.pos = 0
	if up {
		io.pos = len(io.data) / io.width
	}
	if p.u <= 0 {
		p.simple(io, work[:p.values], up)
		return
	}
	v, c := work[:p.values+p.spare], work[p.values+p.spare:p.work()]
	h, r := p.a+1, p.u+1
	w := holeWalk{
		holeLayout: p, io: io, buf: v, up: up,
		stack: c[:h], off: c[h : 2*h], free: c[2*h : 3*h],
		row: c[3*h : 3*h+r], route: c[3*h+r:],
	}
	w.stack[0] = int64(p.k)
	if up {
		w.cursor = p.n
	}
	w.lengths(p.k, p.u)
	start := int64(0)
	if p.identity {
		start = int64(p.n)
	}
	for t := p.u; t >= 0; t-- {
		if p.mask>>t&1 != 0 {
			w.off[t] = start
			start += w.row[t]
		}
	}

	// The same z=d+t names the displaced layer pointer and its spare.
	// Strict gaps use only missing indices. Read-only left edges use
	// selected indices instead. These two sets cannot collide.
	for m := p.mask; m != 0; m &= m - 1 {
		i := bits.TrailingZeros64(m)
		j := min(p.a, bits.TrailingZeros64(m&(m-1)))
		// From C(k-d+1,i), peel off C(k-d,i-1). The remainder
		// C(k-d,i) is the next step's input or the read-only slot.
		left := holeExactRatio(w.row[i], p.k-i, p.k)
		if i > 0 {
			for d := 2; d <= j-i; d++ {
				w.free[i+d-1] = start
				n := holeExactRatio(left, i, p.k-d+1)
				start += n
				left -= n
			}
		}
		if p.preserve && j < p.a {
			w.free[j] = start
			start += left
		}
	}

	w.run()

}

// The length row is transient and is reconstructed after every child.
// For 0 <= t <= u <= a <= k/2, C(n,t) <= C(k,a).
func (w *holeWalk) lengths(n, last int) {
	w.row[0] = 1
	for t := 1; t <= last; t++ {
		w.row[t] = holeExactRatio(w.row[t-1], n-t+1, t)
	}
}

// Bits t..t+d describe exactly why the local degree t is needed.
// A right boundary containing only bit t aliases a parent's prefix.
// An immutable left boundary contains only the bit t+d.
func (w *holeWalk) window(d, t int) uint64 {
	return (w.mask >> t) & ((uint64(1) << (d + 1)) - 1)
}

func (w *holeWalk) shared(d int, window uint64) bool {
	return d > 0 && window == 1 ||
		w.up && w.preserve && window == uint64(1)<<d
}

// Identity is separate. Even when there are holes, every ancestor
// route f..u exists: its window reaches a-1 and therefore includes u.
func (w *holeWalk) take(f int) int64 {
	x := w.io.pull()
	if w.identity {
		w.buf[w.cursor] = x
	}
	for t := f; t <= w.u; t++ {
		w.buf[int64(w.cursor)+w.route[t]] += x
	}
	w.cursor++
	return x
}

func (w *holeWalk) begin(d, f int) {
	x := w.take(f)
	last := min(f-1, w.u)
	w.lengths(f, last)
	for t := max(0, w.lo-d); t <= last; t++ {
		win := w.window(d, t)
		if win == 0 {
			continue
		}
		i := w.off[d+t]
		dst := w.buf[i : i+w.row[t]]
		if w.shared(d, win) {
			for p := range dst {
				dst[p] += x
			}
		} else {
			for p := range dst {
				dst[p] = x
			}
		}
	}
}

func (w *holeWalk) emit(d, f int) {
	w.cursor--
	first := max(0, w.lo-d)
	x := w.buf[w.off[d+first]]
	for t := first; t <= min(f-1, w.u); t++ {
		if w.window(d, t) == 0 {
			continue
		}
		start := w.off[d+t]
		end := start + w.row[t]
		if t == first {
			start++
		}
		for _, v := range w.buf[start:end] {
			x += v
		}
	}
	for t := f; t <= w.u; t++ {
		x += w.buf[int64(w.cursor)+w.route[t]]
	}
	if w.identity {
		x += w.buf[w.cursor]
	}
	w.io.put(x)
}

// Before descent update high offsets first. The lower parent offset
// is still intact when the current child needs the prefix.
func (w *holeWalk) enter(d, f, j int) {
	w.lengths(j, min(f-1, w.u))
	if t := f - 1; t <= w.u {
		w.route[t] = w.off[d+t] - int64(w.cursor)
		if w.up {
			w.route[t] += w.row[t]
		}
	}
	for t := min(f-2, w.u); t >= max(0, w.lo-d-1); t-- {
		p, q := w.window(d, t), w.window(d, t+1)
		z := d + t + 1
		if q == 0 {
			if p != 0 {
				w.off[z] = w.off[z-1]
			}
			continue
		}
		tail := w.off[z] + w.row[t+1]
		private := p != 0 && w.shared(d, q)
		if private {
			w.off[z], w.free[z] = w.free[z], w.off[z]
		} else {
			w.off[z] = tail
		}
		if !w.up || p == 0 {
			continue
		}
		n, i, dst := w.row[t], w.off[z-1], w.off[z]
		left, out := w.buf[i:i+n], w.buf[dst:dst+n]
		if private {
			right := w.buf[tail : tail+n]
			for h, v := range left {
				out[h] = v + right[h]
			}
		} else {
			for h, v := range left {
				out[h] += v
			}
		}
	}
}

// Recover the row from the saved child size, and masks from d and t.
// Ascending t restores the parent's prefix before its tail is merged.
func (w *holeWalk) leave(d, f, j int) {
	w.lengths(j, min(f-1, w.u))
	for t := max(0, w.lo-d-1); t <= min(f-2, w.u); t++ {
		q := w.window(d, t+1)
		if q == 0 {
			continue
		}
		p, z := w.window(d, t), d+t+1
		src := w.off[z]
		private := p != 0 && w.shared(d, q)
		if private {
			w.off[z], w.free[z] = w.free[z], w.off[z]
		} else {
			w.off[z] -= w.row[t+1]
		}
		if w.up || p == 0 {
			continue
		}
		n, dst := w.row[t], w.off[z-1]
		in, left := w.buf[src:src+n], w.buf[dst:dst+n]
		if private {
			tail := w.off[z] + w.row[t+1]
			right := w.buf[tail : tail+n]
			for h, v := range in {
				left[h] += v
				right[h] += v
			}
		} else {
			for h, v := range in {
				left[h] += v
			}
		}
	}
}

func (w *holeWalk) run() {
	d, entering := 0, true
	for {
		f, n := w.a-d, int(w.stack[d])
		if f == 1 {
			// u>=1: at this depth degree zero cannot be a shared
			// right boundary, even if degree zero itself is selected.
			if w.up {
				w.row[0] = 1
				for range n {
					w.emit(d, 1)
				}
			} else {
				s := w.take(1)
				for i := 1; i < n; i++ {
					s += w.take(1)
				}
				w.buf[w.off[d]] = s
			}
		} else {
			if entering {
				if w.up {
					w.stack[d+1] = int64(n)
				} else {
					w.begin(d, f)
					w.stack[d+1] = int64(f)
				}
			} else {
				w.leave(d, f, int(w.stack[d+1]))
				if !w.up {
					w.stack[d+1]++
				}
			}
			j := int(w.stack[d+1])
			if w.up && j > f || !w.up && j < n {
				if w.up {
					j--
					w.stack[d+1]--
				}
				w.enter(d, f, j)
				d++
				entering = true
				continue
			}
			if w.up {
				w.lengths(f, min(f-1, w.u))
				w.emit(d, f)
			}
		}
		if d == 0 {
			return
		}
		d--
		entering = false
	}
}

// The mask contains the total, the original values or both.
// These cases do not require the frame arrays.
func (p holeLayout) simple(io *bandStream, v []int64, up bool) {
	if up {
		for i := p.n - 1; i >= 0; i-- {
			var x int64
			if p.identity {
				x = v[i]
				if p.mask != 0 {
					x += v[p.n]
				}
			} else {
				x = v[0]
			}
			io.put(x)
		}
		return
	}
	if p.mask == 0 {
		for i := range v {
			v[i] = io.pull()
		}
		return
	}
	x := io.pull()
	if p.identity {
		v[0] = x
	}
	for i := 1; i < p.n; i++ {
		a := io.pull()
		if p.identity {
			v[i] = a
		}
		x += a
	}
	v[len(v)-1] = x
}
