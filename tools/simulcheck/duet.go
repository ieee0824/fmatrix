package main

import "fmatrix/internal/benchpair"

type duetPlan struct {
	m, k, h int
	table   *duetTable
	left    []byte
	right   [benchpair.Changes][]byte
	scratch []float32
}
type duetStats struct{ rows, bad, groups, dots int }

func (r *rowData) duetPlan() *duetPlan {
	if r.m < 1 || r.n < 5 || r.n%5 != 0 {
		panic("duet shape")
	}
	p := &duetPlan{m: r.m, k: r.k, h: r.n / 5, table: duetLookup(r.k), left: storePlain(r.a), scratch: make([]float32, 2*(r.n/5))}
	for j, b := range r.b {
		p.right[j] = fifthCodes(b, r.k, r.n)
	}
	return p
}

// A nonfinite value in either input propagates through e and into
// the fifth answer. No support mask or expanded backup is needed.
func (p *duetPlan) repair(j int, a, dst, raw []float32, st *duetStats) {
	st.rows++
	h := p.h
	for col, w := range dst[4*h:][:h] {
		if scaledFinite(w) {
			continue
		}
		st.groups++
		if !scaledFinite(raw[col]) {
			st.bad++
		}
		if !scaledFinite(raw[h+col]) {
			st.bad++
		}
		var sum [5]int
		for l, x := range a {
			row := &tritTable[p.right[j][l*h+col]]
			for i := range sum {
				sum[i] += int(x) * int(row[i])
			}
		}
		for i, y := range sum {
			dst[col+i*h] = float32(y)
		}
		st.dots += 5
	}
}
