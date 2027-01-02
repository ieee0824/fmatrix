package main

// The signed Gram sum on any d<=6 coordinates is bounded above by
// the sum of the d largest row costs, even when several ties coincide.
func sixCosts(m *overlapMasks, j, h, q, lane int) (v sixLargest) {
	var lines [2 * sixSpan][]geoMask
	var top [2 * sixSpan]sidonLargest
	for i := range lines {
		col := lane + (i%sixSpan)*q + (i/sixSpan)*h
		lines[i] = m.b[j][col*m.words:][:m.words]
		for a := 0; a < i; a++ {
			z := sidonAbs(geoDot(lines[i], lines[a]))
			top[i].add(z, 6)
			top[a].add(z, 6)
		}
	}
	for i, t := range top {
		col := lane + (i%sixSpan)*q + (i/sixSpan)*h
		v.add(m.columns[j][col] + t[0] + t[1] + t[2] + t[3] + t[4])
	}
	return
}

type sixPlan struct {
	rule                          sixRule
	m                             *overlapMasks
	h, q, k, width                int
	beta                          [sixSpan]float32
	packed, scratch, delta, score []float32
	costs                         []sixLargest
	bounds                        []sixBound
	limit, energy                 []float32
}

func (r *rowData) sixPlan(j int, m *overlapMasks, base int) *sixPlan {
	rule := sixChoice(r.k, base)
	if r.n <= 0 || r.n%(3*rule.span) != 0 {
		panic("sixsum shape")
	}
	h, q := r.n/3, r.n/(3*rule.span)
	l := (r.k + 1) * q
	p := &sixPlan{
		rule: rule, m: m, h: h, q: q, k: r.k, width: h + q,
		packed: make([]float32, r.k*(h+q)), scratch: make([]float32, h+q),
		delta: make([]float32, q), score: make([]float32, q),
		costs: make([]sixLargest, q), bounds: make([]sixBound, l),
		limit: make([]float32, l), energy: make([]float32, l),
	}
	p.prepare(r.b[j])
	p.thresholds(j)
	return p
}

func (p *sixPlan) thresholds(j int) {
	if p.rule.span == sixSpan {
		for lane := range p.q {
			p.costs[lane] = sixCosts(p.m, j, p.h, p.q, lane)
		}
	}
	for n := 0; n <= p.k; n++ {
		for lane, cost := range p.costs {
			v := p.rule.bound(n, cost)
			index := n*p.q + lane
			p.bounds[index], p.limit[index], p.energy[index] = v, float32(v.radius), float32(v.energy)
		}
	}
}

func (p *sixPlan) prepare(right []int8) {
	h, q, r := p.h, p.q, &p.rule
	for i := range r.span {
		p.beta[i] = -scaledUnit * float32(r.weight[i])
	}
	for l := range p.k {
		b := right[3*h*l:][:3*h]
		dst := p.packed[p.width*l:][:p.width]
		for lane := range q {
			check := 0
			for pos := range r.span {
				i := lane + pos*q
				x, w, y := int(b[i]), int(b[h+i]), int(b[2*h+i])
				dst[i] = scaledUnit * float32(x+r.b*(w+r.c*y))
				check += r.weight[pos] * w
			}
			dst[h+lane] = scaledUnit * float32(check)
		}
	}
}

func (p *sixPlan) scalar(dst, src []float32, lane int, limit float32, energy bool) bool {
	r, h := &p.rule, p.h
	bad := !scaledFinite(src[h+lane])
	delta, score := 0, 0
	if !bad {
		delta = int(src[h+lane] * scaledBack)
	}
	for pos := range r.span {
		i := lane + pos*p.q
		if !scaledFinite(src[i]) {
			bad = true
			continue
		}
		z := int(src[i] * scaledBack)
		x := centeredOdd(z, r.b)
		a := (z - x) / r.b
		w := centeredOdd(a, r.c)
		y := (a - w) / r.c
		dst[i], dst[h+i], dst[2*h+i] = float32(x), float32(w), float32(y)
		if energy {
			score += x*x + w*w
		} else {
			score = max(score, sidonAbs(x), sidonAbs(w))
		}
		delta -= r.weight[pos] * w
	}
	p.score[lane], p.delta[lane] = float32(score), 0
	if bad || delta != 0 {
		p.delta[lane] = 1
	}
	return p.delta[lane] != 0 || float32(score) > limit
}

type sixStats struct {
	alerts, badMain, badCheck, topTests, passedTop, selective, full, dots int
}

func (p *sixPlan) direct(j, row int, dst []float32, i int, st *sixStats) {
	for d := range 3 {
		v := i + d*p.h
		dst[v] = float32(p.m.direct(j, row, v))
	}
	st.dots += 3
}

// Preserve the exact candidates from the fast path. A second test
// handles isolated large residuals without rereading the input matrices.
func (p *sixPlan) repair(j, row int, dst, src, limit []float32, bounds []sixBound, allowTop bool, st *sixStats) {
	r, h, q := &p.rule, p.h, p.q
	for lane := range q {
		if p.delta[lane] == 0 && p.score[lane] <= limit[lane] {
			continue
		}
		st.alerts++
		v := bounds[lane]
		valid := scaledFinite(src[h+lane])
		var replaced uint64
		if valid {
			// A nonfinite primary makes the predicted check unordered.
			// Restore just those triples before trusting the other digits.
			exact := p.delta[lane] == 0
			if !exact {
				delta := int(src[h+lane] * scaledBack)
				for pos := range r.span {
					i := lane + pos*q
					if !scaledFinite(src[i]) {
						st.badMain++
						p.direct(j, row, dst, i, st)
						replaced |= 1 << pos
					}
					delta -= r.weight[pos] * int(dst[h+i])
				}
				exact = delta == 0
			}
			if exact && allowTop {
				st.topTests++
				if r.top(dst[lane:], dst[h+lane:], q, replaced) < v.first {
					st.passedTop++
					continue
				}
			}
			delta := int(src[h+lane] * scaledBack)
			for pos := range r.span {
				i := lane + pos*q
				if replaced&(1<<pos) == 0 && max(sidonAbs(int(dst[i])), sidonAbs(int(dst[h+i]))) > v.radius {
					p.direct(j, row, dst, i, st)
					replaced |= 1 << pos
				}
				delta -= r.weight[pos] * int(dst[h+i])
			}
			if delta == 0 {
				st.selective++
				continue
			}
		} else {
			st.badCheck++
		}
		st.full++
		for pos := range r.span {
			if replaced&(1<<pos) == 0 {
				p.direct(j, row, dst, lane+pos*q, st)
			}
		}
	}
}
