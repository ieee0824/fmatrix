//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func (p *slabPlan) run(w *rowWork, j int, indexed bool) (stats slabStats) {
	if indexed && p.count > 32 {
		panic("too many alarm bits")
	}
	h, k := p.h, p.k
	for first := 0; first < p.m; first += p.rows {
		rows := min(p.rows, p.m-first)
		stride := rows * h
		for b := range p.count {
			pos := b * p.width
			single.SGEMM(p.raw[b*stride:][:stride], w.expanded[first*k+pos:], p.packed[j][pos*h:], rows, min(p.width, k-pos), h, k)
		}
		for i := range rows {
			blocks := p.blocks[(first+i)*p.count:][:p.count]
			raw := p.raw[i*h:]
			dst := w.dst[(first+i)*4*h:][:4*h]
			var failed bool
			if indexed {
				failed = splitSlabBits(blocks, raw, dst, stride, h, p.alert)
			} else {
				failed = splitSlab(blocks, raw, dst, stride, h, p.alert)
			}
			if failed {
				for col, x := range p.alert {
					if x != 0 {
						todo := ^uint64(0) >> (64 - p.count)
						if indexed {
							todo = uint64(uint32(x))
						}
						p.revisit(j, col, stride, blocks, raw, dst, todo, &stats)
					}
				}
			}
		}
	}
	return
}

func init() { slabMethods = makeSlab }

var slabSizes = []struct {
	name        string
	width, rows int
}{
	{"slab", 64, 128}, {"indexed", 64, 128}, {"compact", 64, 16}, {"full", 64, 1536}, {"short56", 56, 128}, {"short48", 48, 128}, {"short32", 32, 128},
}

func makeSlab(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	var cols [benchpair.Changes][]float32
	var stripe [benchpair.Changes]*stripePlan
	var mid [benchpair.Changes]*middlePlan
	var codes [benchpair.Changes][]byte
	for j := range r.b {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		stripe[j] = r.stripe(j, 12)
		mid[j] = r.middlePlan(j, masks)
		codes[j] = quadCodes(r.b[j], r.k, r.n)
	}
	old := r.quartets(quad32, masks)
	old.table.prepare()
	methods := []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("stripe", w.dst, func(j int) { stripe[j].run(r, w, j, cols[j]) }),
		r.verify("middle", w.dst, func(j int) { mid[j].run(r, w, j, cols[j], middleSmart) }),
		r.verify("quartet", w.dst, func(j int) { old.run(w, j, codes[j], true) }),
	}
	packed := r.slabPacked()
	for _, size := range slabSizes {
		p := r.slabs(size.width, size.rows, masks, &packed)
		methods = append(methods, r.verify(size.name, w.dst, func(j int) { p.run(w, j, size.name == "indexed") }))
	}
	return methods
}
