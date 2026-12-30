package main

import (
	"fmatrix/blockstar"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
	"slices"
)

type plan struct {
	fixedWork                 bool
	mul                       func(dst, x, work []int64, n int)
	words, mulCount, addCount int
	bytes                     uint64
	stats                     blockstar.Stats
}

var rules = []blockstar.Rule{
	blockstar.Separate, blockstar.RowsOnly, blockstar.ColsOnly, blockstar.PerKind,
	blockstar.Degree, blockstar.Peel, blockstar.Mixed,
}
var labels = []string{"separate", "rows", "cols", "kind", "degree", "peel", "mixed"}

type recipe struct {
	name    string
	compile func(fixture) plan
}

func extract(f fixture) blockstar.Grid {
	g, err := blockstar.Decompose(f.data, f.m, f.m, f.b, f.b, blockstar.Extract{Scale: true})
	if err != nil {
		panic(err)
	}
	return g
}

func stars(g blockstar.Grid, rule blockstar.Rule) plan {
	p, s, err := g.Compile(blockstar.Options{Rule: rule})
	if err != nil {
		panic(err)
	}
	return plan{mul: func(dst, x, w []int64, n int) {
		if err := p.Mul(dst, x, n, w); err != nil {
			panic(err)
		}
	}, bytes: p.RetainedBytes(), words: p.WorkLen(1), stats: s,
		mulCount: int(s.KernelMultiplies + s.ScaleMultiplies), addCount: int(s.Additions)}
}
func recipes(f fixture) []recipe {
	list := []recipe{{"dense", dense}, {"bsr", bsr}}
	if f.group == "kron" || f.group == "separable" {
		list = append(list, recipe{"kron", func(x fixture) plan { return kron(x, false) }})
		if f.group == "separable" {
			list = append(list, recipe{"outer", func(x fixture) plan { return kron(x, true) }})
		}
	}
	for i, rule := range rules {
		list = append(list, recipe{labels[i], func(d fixture) plan { return stars(extract(d), rule) }})
	}
	return list
}

func (p plan) work(n int) int {
	if p.fixedWork {
		return p.words
	}
	return p.words * n
}

type query struct {
	n            int
	x, want, out []int64
}

func queries(f fixture, n int) query { return queryFrom(f, n, f.right(n)) }

func queryFrom(f fixture, n int, x []int64) query {
	m := f.m
	q := query{n: n, x: x, out: make([]int64, m*n), want: make([]int64, m*n*benchpair.Changes)}
	// i,j,r with a different accumulation order from the microkernels.
	for i := range m {
		for j, t := range f.data[i*m : (i+1)*m] {
			if t == 0 {
				continue
			}
			for k := range benchpair.Changes {
				for r := range n {
					q.want[(k*m+i)*n+r] += t * q.x[(k*m+j)*n+r]
				}
			}
		}
	}
	return q
}

func (q query) method(name string, p plan) single.Method {
	size := len(q.out)
	w := make([]int64, p.work(q.n))
	for j := range w {
		w[j] = -11
	}
	for k := range benchpair.Changes {
		for j := range q.out {
			q.out[j] = -1 - q.want[k*size+j]
		}
		p.mul(q.out, q.x[k*size:][:size], w, q.n)
		if !slices.Equal(q.out, q.want[k*size:][:size]) {
			panic(fmt.Sprintf("wrong %s product %d/%d", name, k, q.n))
		}
	}
	return single.Method{Name: name, Run: func() {
		for k := range benchpair.Changes {
			p.mul(q.out, q.x[k*size:][:size], w, q.n)
		}
	}}
}
func doubles(x []int64) []float64 {
	v := make([]float64, len(x))
	for i, z := range x {
		v[i] = float64(z)
	}
	return v
}
func (q query) blas(f fixture) single.Method {
	if !f.exact64 {
		panic("inexact double case")
	}
	a, b := doubles(f.data), doubles(q.x)
	size := len(q.out)
	out := make([]float64, size)
	for k := range benchpair.Changes {
		single.DoubleSequence(out, a, b[k*size:][:size], f.m, f.m, q.n, 1)(1)
		for i, x := range out {
			if x != float64(q.want[k*size+i]) {
				panic("FP64 mismatch")
			}
		}
	}
	batch := single.DoubleSequence(out, a, b, f.m, f.m, q.n, benchpair.Changes)
	for i := range out {
		out[i] = -1 - float64(q.want[(benchpair.Changes-1)*size+i])
	}
	batch(1)
	for i, v := range out {
		if v != float64(q.want[(benchpair.Changes-1)*size+i]) {
			panic("FP64 batch mismatch")
		}
	}
	return single.Method{Name: "blas", Run: func() { batch(1) }, Batch: batch}
}
func add(ms []single.Method, m single.Method) []single.Method {
	ms = append(ms, m)
	if m.Name == "mixed" {
		m.Name = "duplicate"
		ms = append(ms, m)
	}
	return ms
}

func products(f fixture, n int) []single.Method {
	q := queries(f, n)
	var ms []single.Method
	for _, r := range recipes(f) {
		ms = add(ms, q.method(r.name, r.compile(f)))
	}
	if f.exact64 && single.DoubleSequence != nil {
		ms = add(ms, q.blas(f))
	}
	return ms
}

var keep plan
var keep64 []float64

func setup(f fixture) []single.Method {
	var ms []single.Method
	limit := min(128, max(1, (32<<20)/(64*len(f.data))))
	for _, r := range recipes(f) {
		if r.name == "dense" {
			continue
		}
		ms = add(ms, single.Method{Name: r.name, Cap: limit, Run: func() { keep = r.compile(f) }})
	}
	if f.exact64 && single.DoubleSequence != nil {
		ms = add(ms, single.Method{Name: "blas", Cap: limit, Run: func() { keep64 = doubles(f.data) }})
	}
	// Price an already encoded input independently from the dense case.
	g := extract(f)
	ms = add(ms, single.Method{Name: "grid", Cap: limit, Run: func() { keep = stars(g, blockstar.Mixed) }})
	return ms
}
