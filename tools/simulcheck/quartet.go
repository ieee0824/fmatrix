package main

type quartetPlan struct {
	b, h, n       int
	left, product []float32
	limit, peak   []int
	masks         *overlapMasks
	table         *quadAux
}

type quartetStats struct {
	rejects, fast, inspected, wide, common, dots, changed int
}

// Compact plans use 15 bits for three carries in each of four
// quartets. The fixed plans use one nibble and two bytes. Require
// complete groups here: the public API does not use these plans.
func (r *rowData) quartets(b int, masks *overlapMasks) *quartetPlan {
	if r.m%64 != 0 || r.m < 64 || r.n < 1 || r.k < 1 || r.k > 1152 || b == quad129 && r.k > 1024 {
		panic("unsupported quartet shape")
	}
	h, k := r.m/4, r.k
	words := h / 4
	if b == quad129 || b == quad145 {
		words += h / 16
	} else if b != quad25 && b != quad32 {
		panic("unsupported quartet radix")
	}
	p := &quartetPlan{b: b, h: h, n: r.n, left: make([]float32, h*k), product: make([]float32, h*r.n),
		limit: make([]int, h), peak: make([]int, h/4), masks: masks, table: newQuadAux(k, r.n, words)}
	p.pack(r)
	return p
}

// The bare-metal checks run this loop with static storage.
func (p *quartetPlan) pack(r *rowData) {
	h, k, b, masks := p.h, r.k, p.b, p.masks
	clear(p.peak)
	clear(p.table.input)
	for i := range h {
		mass := 0
		for l := range k {
			var d quadDigits
			for a := range d {
				d[a] = int(r.a[(i+a*h)*k+l])
			}
			val := d.primary(b)
			mass += oddAbs(val)
			p.left[i*k+l] = float32(val)
			if b == quad25 || b == quad32 {
				p.table.set(i/4, l, d.narrow(b)<<(15*(i%4)))
			} else {
				lo, hi := d.wide()
				p.table.set(i/4, l, hi<<(16*(i%4)))
				p.table.set(h/4+i/16, l, lo<<(4*(i%16)))
			}
		}
		p.limit[i] = (1 << 25) - mass
		if b == quad32 {
			p.peak[i/4] = max(p.peak[i/4], masks.weight[i], masks.weight[i+h], masks.weight[i+2*h])
		}
	}
}

// Use the observed integer only after proving the whole sum exact.
// Never cast a repaired raw integer back to float32: it can exceed T.
func (p *quartetPlan) observation(j, i, col int, st *quartetStats) int {
	z := int(p.product[i*p.n+col])
	if oddAbs(z) <= p.limit[i] {
		return z
	}
	st.rejects++
	var d quadDigits
	for a := range d {
		d[a] = p.masks.direct(j, i+a*p.h, col)
	}
	st.dots += 4
	return d.primary(p.b)
}

func (p *quartetPlan) store(dst []float32, i, col int, d quadDigits) {
	n, h := p.n, p.n*p.h
	off := i*n + col
	dst[off], dst[off+h], dst[off+2*h], dst[off+3*h] = float32(d[0]), float32(d[1]), float32(d[2]), float32(d[3])
}

// Read a word low to high. If the current carry disagrees by 32n,
// remove the entire spill from the word before interpreting its suffix.
func (p *quartetPlan) inspect(j, i, col int, q *[4]quadDigits, d uint64, dst []float32, st *quartetStats) {
	st.inspected++
	d += 16 * quadUnit
	for g, v := range q {
		var out quadDigits
		prev := 0
		for digit := 0; digit < 3; digit++ {
			a := int(d&31) - 16
			x := v[digit] - p.b*(v[digit+1]-a) - prev
			row := i + g + digit*p.h
			target := 32*p.b - oddAbs(x)
			if p.masks.weight[row] >= target {
				st.wide++
				if p.masks.columns[j][col] >= target {
					st.common++
					if p.masks.common(j, row, col) >= target {
						st.dots++
						truth := p.masks.direct(j, row, col)
						if truth != x {
							st.changed++
							delta := (truth - x) / p.b
							a += delta
							d -= uint64(delta)
							x = truth
						}
					}
				}
			}
			out[digit] = x
			prev = a
			d >>= 5
		}
		out[3] = v[3] - prev
		p.store(dst, i+g, col, out)
	}
}

func (p *quartetPlan) decode(j int, dst []float32, st *quartetStats) {
	if p.b == quad129 || p.b == quad145 {
		for i := 0; i < p.h; i += 16 {
			for col := range p.n {
				var q, out [16]quadDigits
				for g := range q {
					q[g] = quadQuotients(p.b, p.observation(j, i+g, col, st))
				}
				low := p.table.get(p.h/4+i/16, col)
				high := p.table.out[(i/16)*p.n+col]
				quadFixed(&q, low, high, p.b, &out)
				for g, d := range out {
					p.store(dst, i+g, col, d)
				}
			}
		}
		return
	}
	for i := 0; i < p.h; i += 4 {
		for col := range p.n {
			var q [4]quadDigits
			for g := range q {
				q[g] = quadQuotients(p.b, p.observation(j, i+g, col, st))
			}
			d := quadDifference(&q, p.table.get(i/4, col))
			if p.b == quad32 && quadSmall32(d, p.peak[i/4]) {
				st.fast++
				d += 4 * quadUnit
				for g, v := range q {
					p.store(dst, i+g, col, quadRead32(v, d>>(15*g)))
				}
			} else {
				p.inspect(j, i, col, &q, d, dst, st)
			}
		}
	}
}
