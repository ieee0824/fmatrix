//go:build !armprobe || radixprobe

package indexpanel

type RadixMode byte

const (
	RadixMin RadixMode = iota + 1
	RadixWork
	RadixPlain // portable table construction and corrections
	RadixGo    // also use a portable table cross
)

// RadixPlan has the same prefix and fallback conventions as AxisPlan.
// Instead of two lists of lines it stores one list per digit, with
// their radices. The chosen split q is an interior cumulative product.
type RadixPlan AxisPlan

func (p *RadixPlan) Bytes() int    { return (*AxisPlan)(p).Bytes() }
func (p *RadixPlan) Encoded() bool { return (*AxisPlan)(p).Encoded() }
func (p *RadixPlan) Span() int     { return (*AxisPlan)(p).Span() }
func (p *RadixPlan) WorkLen4() int { return (*AxisPlan)(p).WorkLen4() }

func (p *RadixPlan) Profile() (digits, corrections int) {
	if !p.Encoded() {
		return 0, 0
	}
	data := p.data[4+int(p.data[3]):]
	for u := 1; u < p.m; digits++ {
		r := int(data[0]) + 256*int(data[1])
		data = data[2:]
		for range r {
			data = data[1+int(data[0]):]
		}
		u *= r
	}
	return digits, len(data) / 3
}

// Refit just the winning digit for each column. Its deviation from the
// chosen base goes into one signed list. Tie votes keep that base.
func (g *radixGraph) masks(x []int8, c radixChoice) (cutMask, []cutMask) {
	var offsets, steps [16]int
	n, maxWidth, u := 0, 0, 1
	for i, id := range c.edges[:c.n] {
		offsets[i], steps[i] = n, u
		r := g.edges[id].width
		n += r
		u *= r
		maxWidth = max(maxWidth, r)
	}
	table := make([]cutMask, n)
	votes := make([]uint16, maxWidth)
	var base cutMask
	for j := range g.k {
		best := radixInfinity
		chosen := 0
		for i, id := range c.edges[:c.n] {
			price := g.votes[id*g.k+j].bill(g.price)
			if price.less(best) {
				best, chosen = price, i
			}
		}
		width := g.edges[c.edges[chosen]].width
		step := steps[chosen]
		rows := g.m / width
		counts := votes[:width]
		clear(counts)
		off := j
		for range g.m / (width * step) {
			for z := range width {
				h := counts[z]
				for range step {
					h += uint16(x[off])
					off += g.k
				}
				counts[z] = h
			}
		}
		fit := axisVote(counts, rows, g.price, false)
		if fit.score != best.units || fit.errors != best.errors {
			panic("digit votes disagree")
		}
		if fit.base {
			base.toggle(j)
		}
		for z, h := range counts {
			if 2*int(h) != rows && (2*int(h) > rows) != fit.base {
				table[offsets[chosen]+z].toggle(j)
			}
		}
	}
	return base, table
}

// Expand nominal binary masks into the two small halves for encoding
// corrections. This buffer belongs to setup and is never read by Mul4.
func (g *radixGraph) patches(out []byte, x []int8, c radixChoice, base cutMask, tables []cutMask) {
	low, high := c.q, g.m/c.q
	buf := make([]cutMask, low+high)
	step := 1
	for _, id := range c.edges[:c.n] {
		w, stride := buf[:low], step
		if step >= low {
			w, stride = buf[low:], step/low
		}
		r := g.edges[id].width
		for z, d := range tables[:r] {
			for t := z * stride; t < len(w); t += stride * r {
				for i := t; i < t+stride; i++ {
					w[i] = w[i].xor(d)
				}
			}
		}
		tables = tables[r:]
		step *= r
	}
	for i, a := range buf[low:] {
		p := a.xor(base)
		for j, b := range buf[:low] {
			t := i*low + j
			row := p.xor(b)
			for col, v := range x[t*g.k : (t+1)*g.k] {
				if row.get(col) != byte(v) {
					out[0], out[1], out[2] = byte(t), byte(t>>8), byte(col)|(1-byte(v))<<7
					out = out[3:]
				}
			}
		}
	}
	if len(out) != 0 {
		panic("missing digit corrections")
	}
}

func (g *radixGraph) encode(x []int8, c radixChoice, mode RadixMode) []byte {
	base, masks := g.masks(x, c)
	n := c.cost.units - (g.price-3)*c.cost.errors - g.scratch(c.q)
	out := make([]byte, n)
	out[0], out[1], out[2] = byte(mode), byte(c.q), byte(c.q>>8)
	out[3] = byte(axisLine(base, cutMask{}, out[4:]))
	at := 4 + int(out[3])
	lines := masks
	for _, id := range c.edges[:c.n] {
		r := g.edges[id].width
		out[at], out[at+1] = byte(r), byte(r>>8)
		at += 2
		for _, line := range lines[:r] {
			d := axisLine(line, base, out[at+1:])
			out[at] = byte(d)
			at += d + 1
		}
		lines = lines[r:]
	}
	if n-at != 3*c.cost.errors {
		panic("radix code length")
	}
	if n > at {
		g.patches(out[at:], x, c, base, masks)
	}
	return out
}

// PackRadix finds the exact minimum among all ordered factorizations,
// assignments to digits, and interior splits. The input remains in its
// original order. Retain a conventional plan if it wins or ties.
func PackRadix(x []int8, m, k int, mode RadixMode) (*RadixPlan, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k || mode < RadixMin || mode > RadixGo {
		return nil, ErrShape
	}
	d := 0
	for t := range m {
		count := 0
		for _, v := range x[t*k : (t+1)*k] {
			if uint8(v) > 1 {
				return nil, ErrShape
			}
			count += int(v)
		}
		if t == 0 {
			d = count
		} else if count != d {
			d = -1
		}
	}
	price := 3
	if mode == RadixWork {
		price = 11
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = d * m
	}
	p := &RadixPlan{m: m, k: k}
	if limit > 0 {
		g := newRadixGraph(m, k, price)
		if c := g.solve(x, limit, true); c.q != 0 {
			p.data = g.encode(x, c, mode)
			return p, nil
		}
	}
	var err error
	if d < 0 {
		p.lut, err = PackBinaryLUT(x, m, k, 8)
	} else {
		p.direct, err = PackDirect(x, m, k)
	}
	return p, err
}
