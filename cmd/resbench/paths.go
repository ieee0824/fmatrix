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

func (e *experiment) exactPaths(dense info) {
	if !e.want("select", "setup", "select-first") {
		return
	}
	a, b, c, m, k, n := e.a, e.b, e.c, e.m, e.k, e.n
	build := func() (*residual.Product, bool) { return residual.TryExact(a, b, m, k, n) }
	useDense := func() {
		if single.SGEMM != nil {
			single.SGEMM(c, a, b, m, k, n, k)
		} else {
			fm.Mul(c, a, b, m, k, n)
		}
	}
	p, ok := build()
	s := dense
	s.route = "go"
	if single.SGEMM != nil {
		s.route = "blas"
	}
	if ok {
		z := p.Stats()
		mark := make([]uint64, p.ScratchWords())
		s = info{bytes: z.LeftBytes + z.RightBytes, scratch: z.ScratchBytes, products: z.Products, adds: z.RestoreAdds, left: z.LeftNNZ, right: z.RightNNZ, retained: p.RetainedBytes(), route: "left", grid: "true"}
		if p.Both() {
			s.route = "both"
		}
		e.add("select", func() { p.Mul(c, mark) }, s, 0)
	} else if single.SGEMM != nil {
		e.addBLAS("select", s, false)
	} else {
		e.add("select", useDense, s, 0)
	}
	prepare := func() { q, _ := build(); runtime.KeepAlive(q) }
	limit := batchCap(prepare)
	e.add("setup", prepare, s, limit)
	e.add("select-first", func() {
		if q, use := build(); use {
			q.Mul(c, make([]uint64, q.ScratchWords()))
		} else {
			useDense()
		}
	}, s, limit)
}

func (e *experiment) leftOnly() {
	if !e.want("left-scan", "left-first", "one", "rle", "rle-first") {
		return
	}
	a, b, c, m, k, n := e.a, e.b, e.c, e.m, e.k, e.n
	build := func() residual.Left {
		l, ok := residual.TryLeft(a, m, k, 0)
		if !ok {
			panic("left compression rejected")
		}
		return l
	}
	l := build()
	s := info{bytes: l.Bytes() + 4*int64(len(b)), retained: l.RetainedBytes() + 4*int64(len(b)), products: int64(l.Nonzeros()) * int64(n), adds: int64(m-1) * int64(n), left: l.Nonzeros(), right: len(b), route: "left"}
	count := max(1, int((32<<20)/max(1, l.RetainedBytes())))
	e.add("one", func() { l.Mul(c, b, n) }, s, 0)
	e.add("left-scan", func() { runtime.KeepAlive(build()) }, s, count)
	e.add("left-first", func() { build().Mul(c, b, n) }, s, count)
	if e.want("rle", "rle-first") {
		encode := func() *residual.RLE {
			q, err := residual.EncodeRuns(b, k, n)
			if err != nil {
				panic(err)
			}
			return q
		}
		r := encode()
		s.bytes, s.retained = l.Bytes()+r.Bytes(), l.RetainedBytes()+r.Bytes()
		s.products, _ = r.Counts(l)
		s.right = r.Count()
		s.route = "rle"
		e.add("rle", func() { r.Mul(c, l) }, s, 0)
		e.add("rle-first", func() { encode().Mul(c, build()) }, s, max(1, int((32<<20)/s.retained)))
	}
}

// Some declined plans allocate nothing and complete in nanoseconds.
// Cap those batches by elapsed time, not by the size of the input.
// Do the allocation probes strictly outside the timed region.
func batchCap(run func()) int {
	var peak uint64
	var before, after runtime.MemStats
	for range 2 {
		runtime.ReadMemStats(&before)
		run()
		runtime.ReadMemStats(&after)
		peak = max(peak, after.TotalAlloc-before.TotalAlloc)
	}
	if peak == 0 {
		return 0
	}
	return max(1, int((32<<20)/peak))
}
