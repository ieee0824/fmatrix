package main

import "fmatrix/internal/benchpair"

// No int8 matrix, per-row support data or expansion is retained here.
type fifthPlan struct {
	half, k, h int
	table      *fifthTables
	left       []byte
	right      [benchpair.Changes][]byte
	good       []int32
	scratch    []float32
}
type fifthStats struct{ alerts, broken, bad, dots int }

func (r *rowData) fifthPlan() *fifthPlan {
	if r.m < 2 || r.m%2 != 0 || r.n < 5 || r.n%5 != 0 {
		panic("five-column shape")
	}
	p := &fifthPlan{half: r.m / 2, k: r.k, h: r.n / 5, table: makeFifthTables(r.k), left: storeRows(r.a, r.m, r.k).five,
		good: make([]int32, r.n/5), scratch: make([]float32, 4*(r.n/5))}
	for j, b := range r.b {
		p.right[j] = fifthCodes(b, r.k, r.n)
	}
	return p
}

// Only the expanded left pair and a single right code at each inner
// position are required. On the finite path, congruence alone suffices.
func (p *fifthPlan) repair(j int, left, x, y, raw []float32, s *fifthStats) {
	v, h := p.table.rule, p.h
	for col, good := range p.good {
		if good != 0 {
			continue
		}
		s.alerts++
		finite := true
		for i := range 4 {
			if !scaledFinite(raw[col+i*h]) {
				s.bad++
				finite = false
			}
		}
		if finite {
			upper := centeredOdd(int(y[col]), v.a)
			y[col] = float32(upper)
			last := int(x[col]) + v.a*upper
			for i := range 4 {
				z := int(raw[col+i*h] * scaledBack)
				last = (z - last) / v.b
				low := centeredOdd(last, v.a)
				x[col+(i+1)*h], y[col+(i+1)*h] = float32(low), float32((last-low)/v.a)
			}
		} else {
			var t [5]int
			for l, a := range left {
				r := tritTable[p.right[j][l*h+col]]
				for i := range t {
					t[i] += int(a) * int(r[i])
				}
			}
			for i, z := range t {
				low := centeredOdd(z, v.a)
				x[col+i*h], y[col+i*h] = float32(low), float32((z-low)/v.a)
			}
			s.broken++
			s.dots += 5
		}
	}
}
