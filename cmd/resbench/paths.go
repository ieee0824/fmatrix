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
	if ok {
		e.verify(p)
		s = planInfo(p)
		mark := make([]uint64, p.ScratchWords())
		run = func() { p.MulRuns(c, mark) }
	}
	e.add("auto", run, s, 0)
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
