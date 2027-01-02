//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

// Share the controls, exact inputs and output pointer with the
// right-oriented schedules. Only open uses an external left panel.
type leanSuite struct {
	*tallSuite
	plan     *leanPlan
	rowBytes []byte
	scratch  []float32
}

func (r *rowData) leanSuite() *leanSuite {
	p := r.leanPlan()
	return &leanSuite{tallSuite: r.tallSuite(), plan: p,
		rowBytes: packRowBytes(r.a, r.m, r.k).five, scratch: make([]float32, p.k*(p.t+p.n))}
}

func init() { leanMethods = makeLean }
func makeLean(r *rowData) []single.Method {
	g := r.leanSuite()
	dst := g.w.dst
	methods := []single.Method{
		r.reDense(dst),
		r.verify("plain5", dst, func(j int) { g.ordinary(j) }),
		r.verify("cols5", dst, func(j int) { g.colsProduct(j) }),
		r.verify("pair5", dst, func(j int) { g.paired(j) }),
		r.verify("waves", dst, func(j int) { g.runWaves(dst, nil, j, wavesBalanced) }),
		r.verify("resident", dst, func(j int) { g.runWaves(dst, nil, j, wavesResident) }),
		r.verify("tall", dst, func(j int) { g.apply(j, g.orders[0]) }),
		r.verify("rowpair", dst, func(j int) { g.plan.rowPair(dst, g.rowBytes, j) }),
	}
	for _, v := range g.plan.modes() {
		var ext []float32
		if v.external {
			ext = g.scratch
		}
		methods = append(methods, r.verify(v.name, dst, func(j int) { g.plan.runLean(dst, ext, j, v) }))
	}
	return methods
}
