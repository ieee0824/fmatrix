//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type weSuite struct {
	*wePlan
	r           *rowData
	w           *rowWork
	out         []float32
	plain, cols [benchpair.Changes][]byte
	good        []int32
	waves       *wavesPlan
	warm        [benchpair.Changes]*scaledPlan
	fallback    [benchpair.Changes][]float32
}

func (r *rowData) weSuite() *weSuite {
	p := r.wePlan()
	w := &rowWork{expanded: axisFloat(r.a), dst: make([]float32, r.m*r.n)}
	g := &weSuite{wePlan: p, r: r, w: w, out: make([]float32, r.k*(r.m+r.n)), good: make([]int32, r.n/2), waves: r.wavesPlan()}
	masks := r.supports()
	for j, b := range r.b {
		g.plain[j] = storePlain(b)
		g.cols[j] = storeColumns(b, r.k, r.n)
		g.warm[j] = r.scaledPlan(j, masks, false)
		g.fallback[j] = axisFold(axisFloat(b), r.k, r.n)
	}
	return g
}

func (g *weSuite) ordinary(j int, pair bool) {
	a, b := g.out[:g.m*g.k], g.out[g.m*g.k:]
	if pair {
		wavePairs(g.w.dst, a, b, g.left, g.cols[j], g.m, g.k, g.n)
		return
	}
	readPlain(a, g.left)
	readPlain(b, g.plain[j])
	single.SGEMM(g.w.dst, a, b, g.m, g.k, g.n, g.k)
}
func (g *weSuite) paired(j int) reStats {
	return rePairProduct(g.w.dst, g.left, g.cols[j], g.m, g.k, g.n, g.good)
}
func (g *weSuite) prepared(j int) scaledStats {
	return g.warm[j].run(g.r, g.w, j, g.fallback[j], scaledTop)
}
func (g *weSuite) apply(j int, v weVariant) weStats {
	var ext []float32
	if v.single {
		ext = g.out[:g.k*(g.m+g.width)]
	}
	return g.run(g.w.dst, ext, j, v)
}

func init() { weaveMethods = makeWeave }
func makeWeave(r *rowData) []single.Method {
	g := r.weSuite()
	dst := g.w.dst
	methods := []single.Method{
		r.reDense(dst),
		r.verify("plain5", dst, func(j int) { g.ordinary(j, false) }),
		r.verify("cols5", dst, func(j int) { g.ordinary(j, true) }),
		r.verify("pair5", dst, func(j int) { g.paired(j) }),
		r.verify("waves", dst, func(j int) { g.waves.runWaves(dst, nil, j, wavesBalanced) }),
	}
	for _, v := range weVariants() {
		methods = append(methods, r.verify(v.name, dst, func(j int) { g.apply(j, v) }))
	}
	return append(methods, r.verify("scaled", dst, func(j int) { g.prepared(j) }))
}
