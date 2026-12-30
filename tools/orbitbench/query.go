package main

import (
	"fmt"
	"slices"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/matrixcases"
	"fmatrix/internal/single"
)

type query struct {
	n                 int
	x, expected, save [benchpair.Changes][]int64
	dst               []int64
}

func queries(a instance, n int) query {
	q := query{n: n, dst: make([]int64, n*a.M)}
	for j := range q.x {
		q.x[j] = matrixcases.Inputs(a.K, n, uint64(52177+j), false)
		q.save[j] = slices.Clone(q.x[j])
		q.expected[j] = matrixcases.Product(a.A, q.x[j], a.M, a.K, n)
	}
	return q
}

// Share the four right matrices and the destination. Give each
// method its own dirty scratch, retained across all repetitions.
func (q *query) method(name string, p product) single.Method {
	dst, x, n := q.dst, q.x, q.n
	w := make([]int64, p.WorkLen(n))
	for i := range w {
		w[i] = int64(31*i - 47)
	}
	for range 2 {
		for j, want := range q.expected {
			for i, v := range want {
				dst[i] = ^v
			}
			must(p.Mul(dst, x[j], n, w))
			if !slices.Equal(x[j], q.save[j]) || !slices.Equal(dst, want) {
				panic(fmt.Sprintf("failed %s width %d right %d", name, n, j))
			}
		}
	}
	return single.Method{Name: name, Run: func() {
		for j := range x {
			must(p.Mul(dst, x[j], n, w))
		}
	}}
}

var keep product

func methods(a instance, n int) []single.Method {
	var ms []single.Method
	if n == 0 {
		// Cap temporary allocation per calibrated batch, not the number
		// of independent pairs. No cached signs, partitions or MSTs.
		limit := min(128, max(1, (24<<20)/(len(a.A)*192)))
		for _, name := range roster(a) {
			if name == "dense" {
				continue
			}
			ms = append(ms, single.Method{Name: name, Cap: limit, Run: func() { keep = compile(a, name) }})
		}
		if a.cohort != "basis" {
			ms = benchpair.AddConversions(ms, a.A, limit, a.small())
		}
		return ms
	}
	q := queries(a, n)
	for _, name := range roster(a) {
		ms = append(ms, q.method(name, compile(a, name)))
	}
	if a.cohort != "basis" {
		ms = benchpair.AddExact(ms, a.A, q.x, q.expected, a.M, a.K, n, a.small())
	}
	return ms
}
