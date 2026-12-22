package main

import (
	"fmatrix/residual"
	"strconv"
)

// Compare two paths starting from public events with the methods that
// are given the expanded matrices. Their initial costs are different.
func (e *experiment) events() {
	if e.windows == nil {
		return
	}
	w := e.windows
	ref := e.ref.events
	build := func() *residual.Plan {
		l, r := make([]residual.Change, e.m), make([]residual.Change, e.n)
		for i, x := range w.Earlier {
			l[i] = residual.Change{Vertex: i, Axis: x, Delta: 1}
		}
		for j, x := range w.Later {
			r[j] = residual.Change{Vertex: j, Axis: x, Delta: 1}
		}
		p, err := residual.FromChanges(e.m, e.k, e.n, l, r)
		if err != nil {
			panic(err)
		}
		return p
	}
	p := build()
	e.verify(p)
	if !p.ProductGrid().Exact() || int64(ref[len(ref)-1]) != p.Stats().Products {
		panic("event proof failed")
	}
	s := planInfo(p)
	s.route = "increments"
	marks := make([]uint64, p.ScratchWords())
	e.add("changes", func() { p.MulRuns(e.c, marks) }, s, 0)
	e.add("changes-first", func() {
		q := build()
		if !q.ProductGrid().Exact() {
			panic("stream certificate failed")
		}
		q.MulRuns(e.c, make([]uint64, q.ScratchWords()))
	}, s, max(1, int((32<<20)/(s.retained+int64(e.m+e.n)*24+int64(e.k)*32))))
	s.scratch = int64(p.MergeWords()) * 8
	e.add("merged-changes", func() { p.MulMerged(e.c, marks[:p.MergeWords()]) }, s, 0)
	e.add("merged-changes-first", func() {
		q := build()
		if !q.ProductGrid().Exact() {
			panic("stream certificate failed")
		}
		q.MulMerged(e.c, make([]uint64, q.MergeWords()))
	}, s, max(1, int((32<<20)/(s.retained+int64(e.m+e.n)*24+int64(e.k)*32))))
	e.add("events", func() { w.Count(e.c) }, info{bytes: int64(e.n+e.m) * (strconv.IntSize / 8), route: "events"}, 0)
}
