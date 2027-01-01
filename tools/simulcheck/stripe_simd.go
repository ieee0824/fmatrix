//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

// Expand backwards into the final row-major buffer. Only row zero
// can alias its unread sources (2*(h+q)<=3*h), so preserve that row.
func (p *stripePlan) run(r *rowData, w *rowWork, j int, pair []float32) (stats carryStats) {
	if p.width == 0 {
		single.SGEMM(w.dst, w.expanded, pair, r.m, r.k, (r.n+1)/2, r.k)
		unfoldColumns(w.dst, r.m, r.n)
		return
	}
	single.SGEMM(w.dst, w.expanded, p.packed, r.m, r.k, p.width, r.k)
	h, q, pk := p.h, p.q, p.packet
	for row := r.m - 1; row >= 0; row-- {
		v := w.dst[row*p.width:][:p.width]
		if row == 0 {
			copy(p.scratch, v)
			v = p.scratch
		}
		dst := w.dst[row*r.n:][:r.n]
		clear(p.verify)
		power := 1
		for i := 0; i < h; i += q {
			m := min(q, h-i)
			splitStripe(dst[i:][:m], dst[h+i:][:m], dst[2*h+i:][:m], v[i:][:m], p.verify, pk.b, -pk.u*power, power)
			power *= pk.m
		}
		if !sameCheckRow(v[h:], p.verify) {
			for c, actual := range v[h:] {
				if actual != p.verify[c] {
					p.repair(r, j, row, c, dst, int(actual)-int(p.verify[c]), &stats)
				}
			}
		}
	}
	return
}
