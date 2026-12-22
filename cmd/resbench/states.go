package main

import (
	"fmatrix/residual"
	"fmt"
	"math"
	"slices"
)

// Use the same path builder for all four methods. These forced
// comparisons disable heuristic rejection. Every timed -first method
// includes a dense scan, allocation and an arithmetic certificate.
func (e *experiment) twoStates() {
	if !e.want("diff", "diff-first", "states", "states-first", "ties", "ties-first", "center", "center-first", "state-left", "raw-left", "raw-rle") {
		return
	}
	m, k, n := e.m, e.k, e.n
	build := func() *residual.Plan {
		p, ok := residual.TryPaths(e.a, e.b, m, k, n, residual.Budget{MaxValues: math.MaxInt64, MaxProducts: math.MaxInt64})
		if !ok {
			panic("inexact or invalid predecessor paths")
		}
		return p
	}
	p := build()
	e.verify(p)
	s := planInfo(p)
	s.scratch = int64(p.MergeWords()) * 8
	s.grid = fmt.Sprint(p.ProductGrid().Exact() || p.PeakGrid().Exact())
	if s.grid != "true" {
		panic("missing path certificate")
	}
	s.route = "diff"
	mark := make([]uint64, p.MergeWords())
	e.add("diff", func() { p.MulMerged(e.c, mark) }, s, 0)
	if e.want("diff-first") {
		timed := func() {
			r := build()
			if !r.ProductGrid().Exact() && !r.PeakGrid().Exact() {
				panic("missing path certificate")
			}
			r.MulMerged(e.c, make([]uint64, r.MergeWords()))
		}
		e.add("diff-first", timed, s, batchCap(timed))
	}
	left := p.Left()
	if e.want("raw-left") {
		d := leftInfo(p)
		d.retained = left.RetainedBytes() + int64(4*len(e.b))
		e.add("raw-left", func() { left.Mul(e.c, e.b, n) }, d, 0)
	}
	if e.want("raw-rle") {
		r, err := residual.EncodeRuns(e.b, k, n)
		if err != nil {
			panic(err)
		}
		products, _ := r.Counts(left)
		d := info{bytes: left.Bytes() + r.Bytes(), retained: left.RetainedBytes() + r.Bytes(), left: left.Nonzeros(), right: r.Count(), products: products, adds: int64(m-1) * int64(n)}
		e.add("raw-rle", func() { r.Mul(e.c, left) }, d, 0)
	}
	a, b := make([]float32, len(e.a)), make([]float32, len(e.b))
	for _, rule := range []string{"states", "ties", "center"} {
		if !e.want(rule, rule+"-first") && !(rule == "states" && e.want("state-left")) {
			continue
		}
		fit := func(r *residual.Plan) *residual.StateProduct {
			var q *residual.StateProduct
			var err error
			switch rule {
			case "states":
				q, err = r.Separate()
			case "ties":
				q, err = r.PreferConstant()
			case "center":
				q, err = r.Center(int64(len(e.a)) + int64(len(e.b)))
			}
			if err != nil {
				panic(err)
			}
			return q
		}
		q := fit(p)
		q.Unpack(a, b)
		if !slices.Equal(e.a, a) || !slices.Equal(e.b, b) {
			panic("state pair failed to round-trip")
		}
		if !q.ProductGrid().Exact() && !q.PeakGrid().Exact() {
			panic("missing state pair certificate")
		}
		lc, lp, rc, rp := q.Counts()
		d := info{bytes: q.Bytes(), scratch: int64(q.WorkFloats())*4 + int64(q.ScratchWords())*8, products: q.Products(), adds: -1, grid: "true",
			left: lc + lp, right: rc + rp, changes: lc + rc, corrections: lp + rp, fallbackCols: q.FallbackColumns(), route: rule}
		if q.ConstantRight() {
			d.route += "-constant"
		}
		work, marks := make([]float32, q.WorkFloats()), make([]uint64, q.ScratchWords())
		e.add(rule, func() { q.Mul(e.c, work, marks) }, d, 0)
		if rule == "states" && e.want("state-left") {
			z := q.Left()
			w := make([]float32, n)
			di := info{bytes: z.Bytes() + 4*int64(len(e.b)), scratch: int64(n) * 4, products: int64(lc+lp) * int64(n), left: lc + lp, right: len(e.b), changes: lc, corrections: lp}
			e.add("state-left", func() { z.Mul(e.c, e.b, w, n) }, di, 0)
		}
		if e.want(rule + "-first") {
			timed := func() {
				u := fit(build())
				if !u.ProductGrid().Exact() && !u.PeakGrid().Exact() {
					panic("missing state pair certificate")
				}
				u.Mul(e.c, make([]float32, u.WorkFloats()), make([]uint64, u.ScratchWords()))
			}
			e.add(rule+"-first", timed, d, batchCap(timed))
		}
	}
}

// A direct dense scan. This forced version allows generous count
// budgets but still requires a majority and a certificate on both sides.
func (e *experiment) directCenter() {
	if !e.want("modal", "modal-first") {
		return
	}
	build := func() *residual.StateProduct {
		p, ok := residual.TryCentered(e.a, e.b, e.m, e.k, e.n, residual.Budget{MaxValues: math.MaxInt64, MaxProducts: math.MaxInt64})
		if !ok {
			panic("direct center rejected")
		}
		return p
	}
	p := build()
	a, b := make([]float32, len(e.a)), make([]float32, len(e.b))
	p.Unpack(a, b)
	if !slices.Equal(a, e.a) || !slices.Equal(b, e.b) {
		panic("direct center round trip")
	}
	lc, lp, rc, rp := p.Counts()
	s := info{bytes: p.Bytes(), scratch: 4 * int64(p.WorkFloats()), products: p.Products(), adds: -1, grid: "true", left: lc + lp, right: rc + rp, changes: lc + rc, corrections: lp + rp}
	work := make([]float32, p.WorkFloats())
	e.add("modal", func() { p.Mul(e.c, work, nil) }, s, 0)
	if e.want("modal-first") {
		timed := func() { q := build(); q.Mul(e.c, make([]float32, q.WorkFloats()), nil) }
		e.add("modal-first", timed, s, batchCap(timed))
	}
}
