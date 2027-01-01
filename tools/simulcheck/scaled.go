package main

type scaledPlan struct {
	rule                   scaledRule
	h, q, width            int
	masks                  *overlapMasks
	pending                []middleCap
	packed, scratch, delta []float32
	beta                   [16]float32
}

type scaledStats struct {
	intersections, alerts, badMain, badCheck, badSum, disagree, repaired, dots int
	fallback                                                                   bool
}

func (r *rowData) scaledPlan(j int, m *overlapMasks, stress bool) *scaledPlan {
	if r.n < 1 || r.m < 1 {
		panic("scaled product")
	}
	h, n, k := r.n/3, r.n, r.k
	v := scaledChoice(k, stress)
	if n%3 != 0 || h < 2 || !v.valid() {
		return &scaledPlan{}
	}
	q := (h + v.g - 1) / v.g
	if a := (q + 15) &^ 15; 2*a <= h {
		q = a
	}
	if 2*q > h {
		return &scaledPlan{}
	}
	p := &scaledPlan{h: h, q: q, width: h + q, rule: v, masks: m, packed: make([]float32, k*(h+q)), scratch: make([]float32, h+q), delta: make([]float32, q)}
	p.prepare(k, r.b[j], m.columns[j])
	return p
}

// The guest supplies fixed buffers and can choose an unaligned width.
func (p *scaledPlan) prepare(k int, right []int8, weight []int) {
	h, q, n, v := p.h, p.q, 3*p.h, p.rule
	lo, mid := v.limits()
	for i := range h {
		if weight[i] > lo {
			p.pending = append(p.pending, middleCap{i, lo})
		}
		if weight[i+h] > mid {
			p.pending = append(p.pending, middleCap{i + h, mid})
		}
	}
	for i := range v.g {
		p.beta[i] = -scaledUnit * float32(v.weights[i])
	}
	for t := range k {
		src, dst := right[t*n:][:n], p.packed[t*p.width:][:p.width]
		for lane := range q {
			sum := 0
			for i, pos := lane, 0; i < h; i, pos = i+q, pos+1 {
				x, y, z := int(src[i]), int(src[i+h]), int(src[i+2*h])
				dst[i] = scaledUnit * float32(x+v.b*(y+v.c*z))
				sum += v.weights[pos] * y
			}
			dst[h+lane] = scaledUnit * float32(sum)
		}
	}
}

func (p *scaledPlan) ready(j int, st *scaledStats) bool {
	if p.width == 0 {
		return false
	}
	for _, a := range p.pending {
		for row, w := range p.masks.weight {
			if w > a.limit {
				st.intersections++
				if p.masks.common(j, row, a.col) > a.limit {
					return false
				}
			}
		}
	}
	return true
}

// Ordered comparisons reject both infinities and NaNs. Never convert
// an unverified observation to an integer.
func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return v >= -edge && v <= edge
}

// When a primary was not finite its output triple is unknown. After
// replacing these triples from the exact inputs, the check can still
// certify the others. A bad check itself is never trusted.
func (p *scaledPlan) repair(j, row int, src, dst []float32, selective bool, st *scaledStats) {
	h, q, v := p.h, p.q, p.rule
	for lane, err := range p.delta {
		if err == 0 {
			continue
		}
		st.alerts++
		checkOK := scaledFinite(src[h+lane])
		if !checkOK {
			st.badCheck++
		}
		redo := 0
		if checkOK {
			redo = int(src[h+lane] * scaledBack)
		}
		damaged := false
		for i, pos := lane, 0; i < h; i, pos = i+q, pos+1 {
			if !scaledFinite(src[i]) {
				damaged = true
				st.badMain++
				for t := i; t < 3*h; t += h {
					dst[t] = float32(p.masks.direct(j, row, t))
				}
				st.dots += 3
			}
			// Every surviving middle digit is a small finite integer.
			if checkOK {
				redo -= int(dst[h+i]) * v.weights[pos]
			}
		}
		if checkOK && !damaged {
			if !scaledFinite(err) {
				st.badSum++
			}
			if redo != 0 {
				st.disagree++
			}
		}
		if selective && checkOK && redo == 0 {
			st.repaired++
			continue
		}
		for i := lane; i < h; i += q {
			if !scaledFinite(src[i]) {
				continue
			}
			x, y := p.masks.direct(j, row, i), p.masks.direct(j, row, h+i)
			z := ((int(src[i]*scaledBack)-x)/v.b - y) / v.c
			dst[i], dst[i+h], dst[i+2*h] = float32(x), float32(y), float32(z)
			st.dots += 2
		}
	}
}

func scaledScalar(p *scaledPlan, dst, src []float32, lane int, plain bool) bool {
	h, q, v := p.h, p.q, p.rule
	diff := src[h+lane]
	var predicted float32
	for pos, i := 0, lane; i < h; pos, i = pos+1, i+q {
		if !scaledFinite(src[i]) {
			// Leave the other finite triples available for the recheck.
			diff = src[i] - src[i]
			continue
		}
		raw := int(src[i] * scaledBack)
		r := centeredOdd(raw, v.b)
		a := (raw - r) / v.b
		t := centeredOdd(a, v.c)
		dst[i], dst[i+h], dst[i+2*h] = float32(r), float32(t), float32((a-t)/v.c)
		if plain {
			predicted += float32(v.weights[pos] * t)
		} else {
			diff += p.beta[pos] * float32(t)
		}
	}
	if plain {
		diff = diff*scaledBack - predicted
	}
	p.delta[lane] = diff
	return diff != 0
}
