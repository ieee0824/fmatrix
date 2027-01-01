//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"simd"
)

func init() { energyMethods = makeEnergy }

// One reusable scratch buffer for both input-only Gram products. Explicit
// transposition and packing of the upper triangles are part of rebuild.
type gramScratch struct{ transpose, gram []float32 }

func (p *energyPlan) setupScratch() gramScratch {
	return gramScratch{make([]float32, p.k*max(2*p.h, p.n)), make([]float32, p.k*p.k)}
}

func (g gramScratch) prepare(src []float32, rows, cols int, left bool, dst []int32) {
	for a := 0; a < rows; a += 32 {
		for b := 0; b < cols; b += 32 {
			for i := a; i < min(rows, a+32); i++ {
				for j := b; j < min(cols, b+32); j++ {
					g.transpose[j*rows+i] = src[i*cols+j]
				}
			}
		}
	}
	k := rows
	if left {
		k = cols
		single.SGEMM(g.gram, g.transpose, src, k, rows, k, rows)
	} else {
		single.SGEMM(g.gram, src, g.transpose, k, cols, k, cols)
	}
	index := 0
	// Count off-diagonal products twice in one operand only.
	for i := range k {
		row := g.gram[i*k:][:k]
		dst[index] = int32(row[i])
		index++
		factor := int32(1)
		if left {
			factor = 2
		}
		for _, x := range row[i+1:] {
			dst[index] = factor * int32(x)
			index++
		}
	}
}

func (p *energyPlan) prepareLeft(r *rowData, w *rowWork, g gramScratch) {
	p.pack(r)
	g.prepare(w.expanded, min(r.m, 2*p.h), p.k, true, p.gramA)
}
func (p *energyPlan) prepareRight(r *rowData, w *rowWork, g gramScratch, j int) {
	p.labels(r.b[j], j)
	g.prepare(w.b[j], p.k, p.n, false, p.gramB[j])
}

// |A|<=4096 (factor two included), |B|<=3072. A lane of 128
// products is safely below 2^31. Only reduced chunks enter int64.
func gramDot(a, b []int32) int64 {
	w := simd.Int32s{}.Len()
	b = b[:len(a)]
	var total int64
	i := 0
	var lanes [16]int32
	for i+4*w <= len(a) {
		end := i + min(128*w, ((len(a)-i)/(4*w))*(4*w))
		var s0, s1, s2, s3 simd.Int32s
		for ; i < end; i += 4 * w {
			x, y := a[i:i+4*w:i+4*w], b[i:i+4*w:i+4*w]
			s0 = s0.Add(simd.LoadInt32s(x).Mul(simd.LoadInt32s(y)))
			s1 = s1.Add(simd.LoadInt32s(x[w:]).Mul(simd.LoadInt32s(y[w:])))
			s2 = s2.Add(simd.LoadInt32s(x[2*w:]).Mul(simd.LoadInt32s(y[2*w:])))
			s3 = s3.Add(simd.LoadInt32s(x[3*w:]).Mul(simd.LoadInt32s(y[3*w:])))
		}
		s0.Add(s1).Add(s2.Add(s3)).Store(lanes[:])
		for _, v := range lanes[:w] {
			total += int64(v)
		}
	}
	for ; i < len(a); i++ {
		total += int64(a[i]) * int64(b[i])
	}
	return total
}

// Keep the SIMD width query in a free function. The experimental Go
// specializer fails when cloning this multi-argument receiver method.
func energySpan() int {
	return 512 * simd.Float32s{}.Len()
}

func (p *energyPlan) run(r *rowData, w *rowWork, j int, rep energyRepair, local bool) (st energyStats) {
	n, h, k := p.n, p.h, p.k
	dst := w.dst
	size := h * n
	single.SGEMM(dst[2*size:3*size], p.left, w.b[j], h, k, n, k)
	limit := energySpan()
	for i, base := range p.base {
		for col := 0; col < n; col += limit {
			off, span := i*n+col, min(limit, n-col)
			value, redo := splitEnergy(dst[off:][:span], dst[size+off:][:span], dst[2*size+off:][:span], base)
			st.initial += value
			if redo {
				st.recentered++
			}
		}
	}
	st.expected = gramDot(p.gramA, p.gramB[j])
	st.missing = st.expected - st.initial
	if st.missing < 0 {
		panic("negative energy deficit")
	}
	if st.missing > 0 && local {
		rep.repair(p, r, j, dst, &st)
	}
	if st.missing != 0 {
		st.restart = true
		r.product2(dst, w.pair, w.b[j])
	}
	return
}

func makeEnergy(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	p, fresh := r.energyPlan(), r.energyPlan()
	check := r.checkRows()
	gram, rep := p.setupScratch(), p.scratchRepair()
	p.prepareLeft(r, w, gram)
	var cols [benchpair.Changes][]float32
	for j := range cols {
		p.prepareRight(r, w, gram, j)
		cols[j] = axisFold(w.b[j], r.k, r.n)
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("restart", w.dst, func(j int) { p.run(r, w, j, rep, false) }),
		r.verify("energy", w.dst, func(j int) { p.run(r, w, j, rep, true) }),
		r.verify("checkrow", w.dst, func(j int) { check.run(r, w, j) }),
		r.verify("rebuild", w.dst, func(j int) {
			fresh.prepareLeft(r, w, gram)
			fresh.prepareRight(r, w, gram, j)
			fresh.run(r, w, j, rep, true)
		}),
	}
}
