package main

// Replay a small linear circuit, not just counts. At a definition i
// form input[i] + accumulator and clear the accumulator. At a use,
// output the value and add it to the accumulator. At the very end
// discard the accumulator. Adjoint uses receive both an external
// contribution and the gradient of the next definition, if any.
// All values are uint64 residues, including the reference circuit.
func input(i int) uint64  { return 0x9e3779b97f4a7c15 * uint64(i+17) }
func weight(i int) uint64 { return 0x8000000012791e1f * uint64(i+9) }

type traffic struct{ reads, writes int }

type cell struct {
	word uint64
	live bool
}

type memory struct {
	fast, slow []cell
	io         traffic
}

func (m *memory) address(r record, b bank) *cell {
	switch b {
	case fastBank:
		return &m.fast[r.fast]
	case slowBank:
		return &m.slow[r.slow]
	default:
		panic("transfers: missing address")
	}
}

func (m *memory) get(r record, b bank, release bool) uint64 {
	c := m.address(r, b)
	if !c.live {
		panic("transfers: read of empty slot")
	}
	if b == slowBank {
		m.io.reads++
	}
	if release {
		c.live = false
	}
	return c.word
}

func (m *memory) put(r record, b bank, v uint64) {
	c := m.address(r, b)
	if c.live {
		panic("transfers: overwriting live slot")
	}
	if b == slowBank {
		m.io.writes++
	}
	c.word, c.live = v, true
}

// replay uses the packed streams alone. The caller checks the value
// emitted at every use and the adjoint returned at every definition.
func (p *tape) replay(back bool, emit func(int, uint64)) traffic {
	m := memory{fast: make([]cell, p.fastSlots), slow: make([]cell, p.slowSlots)}
	var acc uint64
	p.walk(back, func(i int, r record) {
		if back {
			var v uint64
			if r.after != none {
				v = m.get(r, r.after, true)
			}
			if r.move {
				// Undo the spill before the old slow slot is reused.
				m.put(r, fastBank, m.get(r, slowBank, true))
			}
			if r.before == none {
				emit(i, v)
				acc = v
			} else {
				m.put(r, r.before, v+weight(i)+acc)
			}
			return
		}
		var v uint64
		if r.before == none {
			v, acc = input(i)+acc, 0
		} else {
			v = m.get(r, r.before, r.before != r.after)
			emit(i, v)
			acc += v
		}
		if r.move {
			m.put(r, slowBank, m.get(r, fastBank, true))
		}
		if r.after != none && r.before != r.after {
			m.put(r, r.after, v)
		}
	})
	for _, a := range [][]cell{m.fast, m.slow} {
		for i := range a {
			if a[i].live {
				panic("transfers: live slot after replay")
			}
		}
	}
	return m.io
}

type report struct {
	misses, runs, delayed int
	forward, transpose    traffic
}

func (t *trace) verify(hot []bool, p *tape) report {
	// Independent references keep one permanent name per definition.
	val := make([]uint64, len(t.events))
	grad := make([]uint64, len(t.events))
	var acc, lhs, rhs uint64
	for i, x := range t.owner {
		if x == i {
			val[i], acc = input(i)+acc, 0
		} else {
			acc += val[x]
			lhs += val[x] * weight(i)
		}
	}
	acc = 0
	for i := len(t.events) - 1; i >= 0; i-- {
		x := t.owner[i]
		if x == i {
			acc = grad[i]
			rhs += input(i) * grad[i]
		} else {
			grad[x] += weight(i) + acc
		}
	}
	if lhs != rhs {
		panic("transfers: invalid reference adjoint")
	}

	var z report
	z.misses, z.runs = t.counts(hot)
	p.walk(false, func(i int, r record) {
		if (r.before == none) != (t.prev[i] < 0) || (r.after == none) != (t.next[i] < 0) {
			panic("transfers: wrong definition or last-use marker")
		}
		if r.move {
			z.delayed++
		}
	})
	z.forward = p.replay(false, func(i int, v uint64) {
		if x := t.owner[i]; x == i || v != val[x] {
			panic("transfers: incorrect forward value")
		}
	})
	z.transpose = p.replay(true, func(i int, v uint64) {
		if t.owner[i] != i || v != grad[i] {
			panic("transfers: incorrect transposed value")
		}
	})
	if z.forward != (traffic{z.misses, z.runs}) ||
		z.transpose != (traffic{z.misses, z.misses}) ||
		p.slow.n != z.misses+z.runs-z.delayed {
		panic("transfers: replay traffic does not match interval counts")
	}
	return z
}
