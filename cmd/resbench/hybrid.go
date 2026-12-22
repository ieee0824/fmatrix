package main

import (
	"fmatrix/residual"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
)

// Two groups of rows share background features. The first block of
// right rows has only width contributions each. The second and the
// private coordinate of each row are dense. All entries are generated
// from small signed integers and no layout hints reach the algorithms.
func (p *problem) mixed(suffix string, rng *rand.Rand) {
	width, err := strconv.Atoi(suffix)
	m, k, n := p.m, p.k, p.n
	d := (k - m) / 2
	if err != nil || d < 2 || k != m+2*d || width < 1 || width > n || m < 2 {
		panic("require mixR:m x (m+2d) x n with d >= 2 and 1 <= R <= n")
	}
	value := func() float32 { return float32((1 + rng.IntN(7)) * (2*rng.IntN(2) - 1)) }
	pattern := make([]float32, 2*d)
	for t := range pattern {
		pattern[t] = value()
	}
	for i := range m {
		lo := 0
		if i >= m/2 {
			lo = d
		}
		copy(p.a[i*k+lo:], pattern[lo:lo+d])
		p.a[i*k+2*d+i] = value()
	}
	for t := range k {
		if t < d {
			for _, j := range rng.Perm(n)[:width] {
				p.b[t*n+j] = value()
			}
		} else {
			for j := range n {
				p.b[t*n+j] = value()
			}
		}
	}
}

func (e *experiment) mixedProducts() {
	if !e.want("weighted", "storage", "direct", "weighted-first", "storage-first", "weighted-cert", "storage-dense") {
		return
	}
	build := func() *residual.Hybrid {
		h, err := residual.EncodeHybrid(e.b, e.k, e.n)
		if err != nil {
			panic(err)
		}
		return h
	}
	choose := func(h *residual.Hybrid, rule string) residual.Left {
		var w []uint32
		var fee uint32
		if rule == "direct" {
			fee = math.MaxUint32
		}
		if rule == "weighted" {
			w = h.Weights()
		}
		l, err := residual.WeightedLeft(e.a, e.m, e.k, w, fee)
		if err != nil {
			panic(err)
		}
		return l
	}
	h := build()
	y := make([]float32, len(e.b))
	h.Unpack(y)
	if !slices.Equal(e.b, y) {
		panic("hybrid right unpack mismatch")
	}
	x := make([]float32, len(e.a))
	for _, rule := range []string{"direct", "storage", "weighted"} {
		if !e.want(rule, rule+"-first", rule+"-cert", rule+"-dense") {
			continue
		}
		l := choose(h, rule)
		l.Unpack(x)
		if !slices.Equal(e.a, x) {
			panic("hybrid left unpack mismatch")
		}
		exact := h.ProductGrid(l).Exact()
		s := info{route: rule, bytes: h.Bytes() + l.Bytes(), products: h.Products(l), adds: int64(l.Links()) * int64(e.n),
			grid: fmt.Sprint(exact), left: l.Nonzeros(), right: h.Values()}
		e.add(rule, func() { h.Mul(e.c, l) }, s, 0)
		if rule == "storage" {
			b := s
			b.bytes = l.Bytes() + 4*int64(len(e.b))
			b.right = len(e.b)
			b.products = int64(l.Nonzeros()) * int64(e.n)
			b.route = "storage-dense"
			e.add("storage-dense", func() { l.Mul(e.c, e.b, e.n) }, b, 0)
		}
		limit := max(1, int((32<<20)/(s.bytes+int64(e.k)*32)))
		e.add(rule+"-first", func() {
			right := build()
			left := choose(right, rule)
			right.Mul(e.c, left)
		}, s, limit)
		if rule == "weighted" && exact {
			e.add("weighted-cert", func() {
				right := build()
				left := choose(right, rule)
				if !right.ProductGrid(left).Exact() {
					panic("missing hybrid certificate")
				}
				right.Mul(e.c, left)
			}, s, limit)
		}
	}
}

func (e *experiment) stateProducts() {
	if !e.want("state", "state-dense", "state-first", "state-cert", "path-first", "path-hybrid-first") {
		return
	}
	build := func() (*residual.Baseline, *residual.Hybrid) {
		p, err := residual.EncodeBaseline(e.a, e.m, e.k)
		if err != nil {
			panic(err)
		}
		h, err := residual.EncodeHybrid(e.b, e.k, e.n)
		if err != nil {
			panic(err)
		}
		return p, h
	}
	p, h := build()
	x, y := make([]float32, len(e.a)), make([]float32, len(e.b))
	p.Unpack(x)
	h.Unpack(y)
	if !slices.Equal(x, e.a) || !slices.Equal(y, e.b) {
		panic("state unpack mismatch")
	}
	w := make([]float32, e.n)
	exact := p.ProductGrid(h).Exact()
	s := info{bytes: p.Bytes() + h.Bytes(), scratch: int64(4 * e.n), products: p.Products(h), grid: fmt.Sprint(exact), left: p.Changes() + p.Corrections(), right: h.Values(),
		changes: p.Changes(), corrections: p.Corrections(), fallbackCols: p.FallbackColumns()}
	e.add("state", func() { p.MulHybrid(e.c, h, w) }, s, 0)
	d := s
	d.bytes = p.Bytes() + int64(4*len(e.b))
	d.right = len(e.b)
	d.products = int64(d.left) * int64(e.n)
	e.add("state-dense", func() { p.Mul(e.c, e.b, w, e.n) }, d, 0)
	if e.want("path-first", "path-hybrid-first") {
		fromPath := func() *residual.Baseline {
			l, ok := residual.TryLeft(e.a, e.m, e.k, 0)
			if !ok {
				panic("input does not fit predecessor path budget")
			}
			q, err := residual.FromPath(l)
			if err != nil {
				panic(err)
			}
			return q
		}
		q := fromPath()
		q.Unpack(x)
		if !slices.Equal(e.a, x) || q.FallbackColumns() != 0 || q.Changes() != p.Changes() || q.Corrections() != p.Corrections() || q.Products(h) != p.Products(h) {
			panic("inconsistent state representations")
		}
		run := func() { fromPath().Mul(e.c, e.b, make([]float32, e.n), e.n) }
		mixed := func() {
			left := fromPath()
			right, err := residual.EncodeHybrid(e.b, e.k, e.n)
			if err != nil {
				panic(err)
			}
			left.MulHybrid(e.c, right, make([]float32, e.n))
		}
		if e.want("path-first") {
			e.add("path-first", run, d, batchCap(run))
		}
		if e.want("path-hybrid-first") {
			e.add("path-hybrid-first", mixed, s, batchCap(mixed))
		}
	}
	first := func(check bool) {
		q, r := build()
		if check && !q.ProductGrid(r).Exact() {
			panic("missing state certificate")
		}
		q.MulHybrid(e.c, r, make([]float32, e.n))
	}
	if e.want("state-first", "state-cert") {
		limit := batchCap(func() { first(false) })
		e.add("state-first", func() { first(false) }, s, limit)
		if exact {
			e.add("state-cert", func() { first(true) }, s, limit)
		}
	}
}
