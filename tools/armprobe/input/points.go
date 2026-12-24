package main

import (
	"fmt"
	"math/rand/v2"

	"fmatrix/corner"
	"fmatrix/internal/fixture"
)

// Rows and columns have one signed step each. Sorting and permuting
// move complete right-hand marks, preserving all multiplicities.
func steps(m, k, n, d int, shuffle bool) pair {
	if d < 1 || d > min(k, n) {
		panic("bad number of coordinates")
	}
	r := rand.New(rand.NewPCG(935, uint64(m)))
	e := make([]corner.Entry, m)
	f := make([]corner.Entry, n)
	for i := range m {
		e[i] = corner.Entry{Row: int32(i), Col: int32(r.IntN(k)), Value: int64(2*r.IntN(6) - 5)}
	}
	tag := "order"
	order := make([]int, n)
	for j := range n {
		order[j] = j
	}
	if shuffle {
		tag = "perm"
		r.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
	}
	for j := range n {
		f[j] = corner.Entry{Row: int32((j * d / n) * k / d), Col: int32(order[j]), Value: int64(2*((3*j+1)%5) - 5)}
	}
	return fromMarks(fmt.Sprintf("%s-%dx%dx%d-d%d", tag, m, k, n, d), m, k, n, e, f)
}

func positions(q int) []pair {
	var out []pair
	for _, d := range []int{1, q / 8, q / 4, q / 2, q} {
		for _, z := range []bool{false, true} {
			out = append(out, steps(q, q, q, d, z))
		}
	}
	if q == 64 {
		out = append(out, steps(1, 511, 37, 19, true), steps(119, 257, 1, 1, false), steps(127, 337, 521, 17, true))
	}
	return out
}

func gaps(m, k, n, cut int) pair {
	g := must(fixture.CollegeGaps(m, k, n, cut))
	a, b := g.Matrices()
	return pair{name: fmt.Sprintf("gaps-%d-%dx%dx%d", cut, m, k, n), m: m, k: k, n: n, x: a, y: b, before: g.Before, after: g.After}
}
