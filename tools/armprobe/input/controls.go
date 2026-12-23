package main

import (
	"fmt"
	"math/rand/v2"

	"fmatrix/corner"
)

// Pair a dense, full-rank staircase with added
// signed jumps. Move the same number of extra jumps to fewer owners.
// Under both placements the designated marks remain odd, and all
// other marks are even, so both inputs still have full rank.
func exceptions(q, extra, owners int) pair {
	if owners <= 0 || owners > q || extra < 0 || extra > owners*(q-1) {
		panic("exception distribution")
	}
	e, f := make([]corner.Entry, 0, q+extra), make([]corner.Entry, 0, q+extra)
	add := func(i, t int, v int64) {
		e = append(e, corner.Entry{Row: int32(i), Col: int32(t), Value: v})
		f = append(f, corner.Entry{Row: int32(t), Col: int32((q - i) % q), Value: v})
	}
	for i := range q {
		add(i, i, 1)
	}
	for j := range extra {
		i := j % owners
		add(i, (i+1+j/owners)%q, int64(2-4*((j+j/owners)%2)))
	}
	return fromMarks(fmt.Sprintf("steps-%d-extra%d-owners%d", q, extra, owners), q, q, q, e, f)
}

func noise(m, k, n int) pair {
	r := rand.New(rand.NewPCG(5843, uint64(m*9+n)))
	fill := func(count int) []int32 {
		a := make([]int32, count)
		for i := range a {
			a[i] = int32(r.IntN(255) - 127)
		}
		return a
	}
	return pair{name: fmt.Sprintf("noise-%dx%dx%d", m, k, n), m: m, k: k, n: n, x: fill(m * k), y: fill(k * n)}
}

func controls() []pair {
	out := []pair{noise(8, 31, 13), noise(64, 64, 64), noise(128, 257, 1), noise(1, 257, 128)}
	const q = 127
	for _, d := range [][2]int{{0, q}, {q, 2}, {q, q}, {q * 4, 5}, {q * 4, q}} {
		out = append(out, exceptions(q, d[0], d[1]))
	}
	return out
}
