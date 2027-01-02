package main

// The D-1 largest absolute off-diagonal entries in each Gram row
// bound the contribution of every D-column principal submatrix.
type sidonLargest [7]int

func (v *sidonLargest) add(x, d int) {
	if x <= v[d-2] {
		return
	}
	i := d - 2
	for i > 0 && v[i-1] < x {
		v[i] = v[i-1]
		i--
	}
	v[i] = x
}

func sidonGram(m *overlapMasks, j, h, q, lane, span, d int) int {
	var top [2 * sidonMax]sidonLargest
	var lines [2 * sidonMax][]geoMask
	var diagonal [2 * sidonMax]int
	for i := range 2 * span {
		col := lane + (i%span)*q + (i/span)*h
		lines[i] = m.b[j][col*m.words:][:m.words]
		diagonal[i] = m.columns[j][col]
		for a := 0; a < i; a++ {
			x := sidonAbs(geoDot(lines[i], lines[a]))
			top[a].add(x, d)
			top[i].add(x, d)
		}
	}
	limit := 0
	for i := range 2 * span {
		row := diagonal[i]
		for _, x := range top[i][:d-1] {
			row += x
		}
		limit = max(limit, row)
	}
	return limit
}

type sidonPlan struct {
	m                            *overlapMasks
	code                         sidonCode
	k, h, q, span, width         int
	packed, scratch, delta, peak []float32
	factors                      [sidonMax][3]float32
	gram                         []int
	radii                        []float32
}

func (r *rowData) sidonPlan(j int, m *overlapMasks, c sidonCode, span int) *sidonPlan {
	if r.k < 1 || r.k > 1152 || span < 1 || span > c.count || r.n < 3*span || r.n%(3*span) != 0 {
		panic("sidon shape")
	}
	h, q := r.n/3, r.n/(3*span)
	p := &sidonPlan{m: m, code: c, k: r.k, h: h, q: q, span: span, width: h + q,
		packed: make([]float32, r.k*(h+q)), scratch: make([]float32, h+q), delta: make([]float32, q), peak: make([]float32, q),
		gram: make([]int, q), radii: make([]float32, (r.k+1)*q)}
	for pos := range span {
		for d, u := range c.weights[pos] {
			p.factors[pos][d] = -scaledUnit * float32(u)
		}
	}
	p.prepare(r.b[j])
	p.bounds(j)
	return p
}

func (p *sidonPlan) bounds(j int) {
	for lane := range p.q {
		p.gram[lane] = sidonGram(p.m, j, p.h, p.q, lane, p.span, p.code.distance)
	}
	for n := range p.k + 1 {
		for lane, L := range p.gram {
			p.radii[n*p.q+lane] = float32(sidonRadius(p.code.distance, n, L))
		}
	}
}

func (p *sidonPlan) prepare(b []int8) {
	h, q := p.h, p.q
	for l := range p.k {
		in := b[l*3*h:][:3*h]
		row := p.packed[l*p.width:][:p.width]
		for lane := range q {
			check := 0
			for pos := range p.span {
				idx := lane + pos*q
				x, w, y := int(in[idx]), int(in[h+idx]), int(in[2*h+idx])
				row[idx] = scaledUnit * float32(x+sidonB*(w+sidonC*y))
				f := p.code.weights[pos]
				check += x*f[0] + w*f[1] + y*f[2]
			}
			row[h+lane] = scaledUnit * float32(check)
		}
	}
}

type sidonStats struct {
	alerts, badMain, badCheck, recovered, dots int
}

func (p *sidonPlan) scalar(out, raw []float32, lane int, radius float32) bool {
	h := p.h
	ok := scaledFinite(raw[h+lane])
	delta := 0
	if ok {
		delta = int(raw[h+lane] * scaledBack)
	}
	peak := 0
	for pos := range p.span {
		i := lane + pos*p.q
		if !scaledFinite(raw[i]) {
			ok = false
			continue
		}
		x, w, y := sidonSplit(int(raw[i] * scaledBack))
		f := p.code.weights[pos]
		delta -= f[0]*x + f[1]*w + f[2]*y
		peak = max(peak, sidonAbs(x), sidonAbs(w))
		out[i], out[h+i], out[2*h+i] = float32(x), float32(w), float32(y)
	}
	p.peak[lane] = float32(peak)
	p.delta[lane] = 0
	if !ok || delta != 0 {
		p.delta[lane] = 1
	}
	return p.delta[lane] != 0 || float32(peak) > radius
}

// Replace every uncertain triple by exact ternary dots. Rechecking the
// same equation is safe: it now has zero error on the replaced positions,
// and the original Gram bound applies to any subset of the remaining ones.
func (p *sidonPlan) repair(j, row int, out, raw, radii []float32, whole bool, st *sidonStats) {
	h := p.h
	for lane := range p.q {
		if p.delta[lane] == 0 && p.peak[lane] <= radii[lane] {
			continue
		}
		st.alerts++
		valid := scaledFinite(raw[h+lane])
		if !valid {
			st.badCheck++
		}
		var replaced uint64
		var delta int
		if valid {
			delta = int(raw[h+lane] * scaledBack)
		}
		for pos := range p.span {
			i := lane + pos*p.q
			if !scaledFinite(raw[i]) {
				st.badMain++
			}
			if !valid || whole {
				continue
			}
			x, w, y := 0, 0, 0
			if scaledFinite(raw[i]) {
				x, w, y = sidonSplit(int(raw[i] * scaledBack))
			}
			if !scaledFinite(raw[i]) || max(sidonAbs(x), sidonAbs(w)) > int(radii[lane]) {
				x, w, y = p.m.direct(j, row, i), p.m.direct(j, row, h+i), p.m.direct(j, row, 2*h+i)
				st.dots += 3
				replaced |= 1 << pos
			}
			out[i], out[h+i], out[2*h+i] = float32(x), float32(w), float32(y)
			f := p.code.weights[pos]
			delta -= f[0]*x + f[1]*w + f[2]*y
		}
		if valid && !whole && delta == 0 {
			st.recovered++
			continue
		}
		for pos := range p.span {
			if replaced&(1<<pos) != 0 {
				continue
			}
			i := lane + pos*p.q
			for d := range 3 {
				out[i+d*h] = float32(p.m.direct(j, row, i+d*h))
			}
			st.dots += 3
		}
	}
}
