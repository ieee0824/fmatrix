package main

import (
	fm "fmatrix"
	"fmatrix/internal/single"
	"fmatrix/residual"
	"runtime"
)

func (e *experiment) tryPaths(dense info) {
	if !e.want("scan", "auto", "auto-first") {
		return
	}
	a, b, c, m, k, n := e.a, e.b, e.c, e.m, e.k, e.n
	try := func() (*residual.Plan, bool) { return residual.TryPaths(a, b, m, k, n, residual.Budget{}) }
	fallback := func() {
		if single.SGEMM != nil {
			single.SGEMM(c, a, b, m, k, n, k)
		} else {
			fm.Mul(c, a, b, m, k, n)
		}
	}
	p, ok := try()
	s, run := dense, fallback
	s.route = "go"
	if single.SGEMM != nil {
		s.route = "blas"
	}
	if ok {
		e.verify(p)
		s = planInfo(p)
		s.route = "runs"
		mark := make([]uint64, p.ScratchWords())
		run = func() { p.MulRuns(c, mark) }
	}
	if !ok && single.SGEMM != nil {
		e.addBLAS("auto", s, false)
	} else {
		e.add("auto", run, s, 0)
	}
	limit := max(1, int((32<<20)/max(1, s.bytes)))
	e.add("scan", func() { q, _ := try(); runtime.KeepAlive(q) }, s, limit)
	e.add("auto-first", func() {
		if q, use := try(); use {
			q.MulRuns(c, make([]uint64, q.ScratchWords()))
		} else {
			fallback()
		}
	}, s, limit)
}

func (e *experiment) addBLAS(name string, s info, vec bool) {
	if !e.want(name) {
		return
	}
	p := &e.problem
	batch := single.BLASBatch(p.c, p.a, p.b, p.m, p.k, p.n, p.k, vec)
	e.add(name, func() { batch(1) }, s, 0)
	e.methods[len(e.methods)-1].Batch = batch
}

func (e *experiment) sweep(name string, p *residual.Plan, s info) {
	if !e.want(name) {
		return
	}
	q := p.Intervals()
	w := q.NewWork()
	s.scratch = q.WorkBytes()
	s.bytes += q.IndexBytes()
	s.retained += q.IndexBytes()
	e.add(name, func() { q.Mul(e.c, w) }, s, 0)
}

func (e *experiment) ordered() {
	if !e.want("sum", "sum-sweep", "sum-left", "sort") {
		return
	}
	build := func() *residual.Plan {
		q, err := residual.BySum(e.a, e.b, e.m, e.k, e.n)
		if err != nil {
			panic(err)
		}
		return q
	}
	p := build()
	e.verify(p)
	s := planInfo(p)
	s.scratch = 0
	e.add("sum", func() { p.Mul(e.c) }, s, 0)
	e.sweep("sum-sweep", p, s)
	left := p.Left()
	e.add("sum-left", func() { left.Mul(e.c, e.b, e.n) }, leftInfo(p), 0)
	e.add("sort", func() { runtime.KeepAlive(build()) }, s, 1)
}
