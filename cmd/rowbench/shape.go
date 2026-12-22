package main

import (
	"fmatrix/residual"
	"slices"
	"strconv"
	"strings"
)

type shape struct {
	kind    string
	m, k, n int
}

func parse(spec string) shape {
	kind, dim, _ := strings.Cut(spec, ":")
	num := strings.Split(dim, "x")
	if len(num) == 1 {
		num = []string{dim, dim, dim}
	}
	if len(num) != 3 {
		panic("use step:m x k x n without spaces or wide:q")
	}
	var v [3]int
	for i, s := range num {
		x, err := strconv.Atoi(s)
		if err != nil || x < 1 || x > 32768 {
			panic("dimension out of range")
		}
		v[i] = x
	}
	p := shape{kind, v[0], v[1], v[2]}
	if kind != "step" && (kind != "wide" || p.k < 6 || p.k != p.m || p.n != p.m) {
		panic("unknown kind or invalid wide shape")
	}
	return p
}

// step is the same mathematical problem as resbench. For wide the
// left operand is one plus two shifted indicators, the right is one
// plus an identity. Every new left row after the first has four terms.
func (s shape) changes(h int, left bool) []residual.Change {
	out := make([]residual.Change, 0, s.k+4*h)
	add := func(i, t int, x float32) { out = append(out, residual.Change{Vertex: i, Axis: t, Delta: x}) }
	if s.kind == "step" {
		for t := range s.k {
			if t < s.k/h {
				add(0, t, 3)
			} else {
				add(0, t, 1)
			}
		}
		for i := 1; i < h; i++ {
			for t := i * s.k / h; t < (i+1)*s.k/h; t++ {
				add(i, t, 2)
			}
		}
		return out
	}
	shift := h / 2
	for t := range s.k {
		if t == 0 || left && t == shift {
			add(0, t, 2)
		} else {
			add(0, t, 1)
		}
	}
	for i := 1; i < h; i++ {
		if !left {
			add(i, i-1, -1)
			add(i, i, 1)
			continue
		}
		v := [4]int{i - 1, i, (i - 1 + shift) % h, (i + shift) % h}
		slices.Sort(v[:])
		for _, t := range v {
			if t == i || t == (i+shift)%h {
				add(i, t, 1)
			} else {
				add(i, t, -1)
			}
		}
	}
	return out
}

func (s shape) plan() *residual.Plan {
	p, err := residual.FromChanges(s.m, s.k, s.n, s.changes(s.m, true), s.changes(s.n, false))
	if err != nil {
		panic(err)
	}
	if !p.ProductGrid().Exact() {
		panic("missing grid certificate")
	}
	return p
}

func (s shape) expected(i, j int) float32 {
	if s.kind == "step" {
		u, v := (i+1)*s.k/s.m, (j+1)*s.k/s.n
		return float32(s.k + 2*u + 2*v + 4*min(u, v))
	}
	if i == j || j == (i+s.k/2)%s.k {
		return float32(s.k + 4)
	}
	return float32(s.k + 3)
}
