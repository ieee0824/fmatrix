//go:build goexperiment.simd

package main

import "fmatrix/internal/single"

func init() { turnMethods = makeTurn }
func makeTurn(r *rowData) []single.Method {
	g := r.leanSuite()
	dst := g.w.dst
	normal := g.plan.modes()[0]
	methods := []single.Method{
		r.reDense(dst),
		r.verify("plain5", dst, func(j int) { g.ordinary(j) }),
		r.verify("cols5", dst, func(j int) { g.colsProduct(j) }),
		r.verify("pair5", dst, func(j int) { g.paired(j) }),
		r.verify("waves", dst, func(j int) { g.runWaves(dst, nil, j, wavesBalanced) }),
		r.verify("resident", dst, func(j int) { g.runWaves(dst, nil, j, wavesResident) }),
		r.verify("tall", dst, func(j int) { g.apply(j, g.orders[0]) }),
		r.verify("rowpair", dst, func(j int) { g.plan.rowPair(dst, g.rowBytes, j) }),
		r.verify("lean", dst, func(j int) { g.plan.runLean(dst, nil, j, normal) }),
	}
	for _, v := range turnOrders(r.m, r.k, r.n) {
		methods = append(methods, r.verify(v.name, dst, func(j int) { g.runTurn(dst, j, v) }))
	}
	return methods
}
