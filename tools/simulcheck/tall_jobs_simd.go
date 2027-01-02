//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type tallSuite struct {
	*wavesPlan
	w           *rowWork
	a, b        []float32
	plain, cols [benchpair.Changes][]byte
	good        []int32
	orders      []tallOrder
}

func (r *rowData) tallSuite() *tallSuite {
	p := r.wavesPlan()
	if p.extra(wavesResident) > 0 {
		panic("resident control needs external memory")
	}
	g := &tallSuite{
		wavesPlan: p, w: &rowWork{dst: make([]float32, p.m*p.n)},
		a: make([]float32, p.m*p.k), b: make([]float32, p.k*p.n),
		good: make([]int32, p.n/2), orders: tallOrders(p.m, p.k, p.n),
	}
	for j, v := range r.b {
		g.plain[j] = storePlain(v)
		g.cols[j] = storeColumns(v, p.k, p.n)
	}
	return g
}
func (g *tallSuite) ordinary(j int) {
	readPlain(g.a, g.left)
	readPlain(g.b, g.plain[j])
	single.SGEMM(g.w.dst, g.a, g.b, g.m, g.k, g.n, g.k)
}
func (g *tallSuite) colsProduct(j int) bool {
	return wavePairs(g.w.dst, g.a, g.b, g.left, g.cols[j], g.m, g.k, g.n)
}
func (g *tallSuite) paired(j int) reStats {
	return rePairProduct(g.w.dst, g.left, g.cols[j], g.m, g.k, g.n, g.good)
}
func (g *tallSuite) apply(j int, v tallOrder) tallStats {
	var panel []float32
	if v.retain {
		panel = g.b[:g.k*g.l]
	}
	return g.runTall(g.w.dst, panel, j, v)
}

func init() { tallMethods = makeTall }
func makeTall(r *rowData) []single.Method {
	g := r.tallSuite()
	dst := g.w.dst
	methods := []single.Method{
		r.reDense(dst),
		r.verify("plain5", dst, func(j int) { g.ordinary(j) }),
		r.verify("cols5", dst, func(j int) { g.colsProduct(j) }),
		r.verify("pair5", dst, func(j int) { g.paired(j) }),
		r.verify("waves", dst, func(j int) { g.runWaves(dst, nil, j, wavesBalanced) }),
		r.verify("resident", dst, func(j int) { g.runWaves(dst, nil, j, wavesResident) }),
	}
	for _, v := range g.orders {
		methods = append(methods, r.verify(v.name, dst, func(j int) { g.apply(j, v) }))
	}
	return methods
}
