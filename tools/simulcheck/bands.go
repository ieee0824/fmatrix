package main

type bandPlan struct {
	r               bandRule
	h, q, width     int
	masks           *overlapMasks
	limits          []peakLimit
	thresholds      []float32
	packed, scratch []float32
	flags           []float32
	fixedDigits     bool
}

type bandStats struct {
	supportStats
	alerts, checks, raw, digits, unresolved, bypass, dots int
	fallback                                              bool
}

func (r *rowData) bandPlan(j int, masks *overlapMasks, aligned bool) *bandPlan {
	if r.m < 1 || r.k < 1 || r.k > 1152 || r.n < 1 {
		panic("band product shape")
	}
	h, k, n := r.n/3, r.k, r.n
	if h < 2 || n%3 != 0 {
		return &bandPlan{}
	}
	v := bandChoice(k)
	q := (h + v.g - 1) / v.g
	if a := (q + 15) &^ 15; aligned && 2*a <= h {
		q = a
	}
	if 2*q > h || v.checkBound() > 1<<24 {
		return &bandPlan{}
	}
	p := &bandPlan{r: v, h: h, q: q, width: h + q, masks: masks, limits: make([]peakLimit, h),
		thresholds: make([]float32, h), packed: make([]float32, k*(h+q)), scratch: make([]float32, h+q), flags: make([]float32, q), fixedDigits: true}
	mass := make([]int, h+q)
	for l := range k {
		src, dst := r.b[j][l*n:][:n], p.packed[l*p.width:][:p.width]
		for lane := range q {
			check := 0
			for i, g := lane, 0; i < h; i, g = i+q, g+1 {
				x, y, z := int(src[i]), int(src[i+h]), int(src[i+2*h])
				primary := x + v.b*(y+v.c*z)
				dst[i] = float32(primary)
				mass[i] += oddAbs(primary)
				check += v.low[g]*x + v.mid[g]*y
			}
			dst[h+lane] = float32(check)
			mass[h+lane] += oddAbs(check)
		}
	}
	for _, w := range mass[h:] {
		if w+v.checkBound() > 1<<25 {
			return &bandPlan{}
		}
	}
	w := masks.columns[j]
	for i := range h {
		lim := v.limits(mass[i], w[i], w[i+h])
		p.limits[i] = lim
		p.thresholds[i] = float32(v.guard(lim))
		p.fixedDigits = p.fixedDigits && lim.low >= v.b/2+4 && lim.mid >= v.c/2+4
	}
	if p.fixedDigits {
		for i, t := range p.limits {
			p.thresholds[i] = float32(t.raw)
		}
	}
	return p
}

// Revisit only flagged combinations of one output row and one check
// column. The original raw observations stay available throughout.
func (p *bandPlan) confirm(j, row, i, raw, x, y int, st *bandStats) bool {
	l, v, m := p.limits[i], p.r, p.masks
	wide, digit := oddAbs(raw) > l.raw, oddAbs(x) > l.low || oddAbs(y) > l.mid
	if !wide && !digit {
		return true
	}
	st.attempts++
	start := st.words
	if wide {
		st.raw++
		if oddAbs(raw) > 1<<24-512 {
			return false
		}
		cap := m.weight[row]
		weights := m.columns[j]
		lo, mid, hi := min(cap, weights[i]), min(cap, weights[i+p.h]), min(cap, weights[i+2*p.h])
		excess := lo + v.b*(mid+v.c*hi) + oddAbs(raw) - (1 << 25)
		if excess > 0 {
			bc := v.b * v.c
			target := hi - (excess+bc-1)/bc
			if m.trim(j, row, i+2*p.h, target, &st.supportStats) > target {
				return false
			}
		}
	}
	if digit {
		st.digits++
		low, mid := v.p*v.b-1-oddAbs(x), v.q*v.c-v.p-oddAbs(y)
		if m.trim(j, row, i, low, &st.supportStats) > low || m.trim(j, row, i+p.h, mid, &st.supportStats) > mid {
			return false
		}
	}
	if start == st.words {
		st.byWeight++
	}
	st.certified++
	return true
}

func (p *bandPlan) revisit(j, row, lane int, src, dst []float32, st *bandStats) {
	v, h := p.r, p.h
	st.alerts++
	delta := int(src[h+lane])
	ok := true
	for i, g := lane, 0; i < h; i, g = i+p.q, g+1 {
		x, y := int(dst[i]), int(dst[i+h])
		if !p.confirm(j, row, i, int(src[i]), x, y, st) {
			ok = false
			st.unresolved++
			break
		}
		delta -= v.low[g]*x + v.mid[g]*y
	}
	if ok && delta == 0 {
		return
	}
	if ok {
		st.checks++
	}
	st.bypass++
	for i := lane; i < h; i += p.q {
		for col := i; col < 3*h; col += h {
			dst[col] = float32(p.masks.direct(j, row, col))
			st.dots++
		}
	}
}
