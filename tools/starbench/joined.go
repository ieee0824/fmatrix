package main

import (
	"fmatrix/blockstar"
	"fmt"
	"math/rand/v2"
	"unsafe"
)

// These tests keep the support and sizes of the three joined graphs.
// Every product builder sees the complete dense input and the block
// size. Only the setup controls with suffix -known take a Grid.
type joinedSpec struct {
	base    spec
	variant string
}

func joinedCases() []joinedSpec {
	var v []joinedSpec
	for _, s := range roster() {
		if s.group != "joined" {
			continue
		}
		for _, k := range []string{"original", "scales", "low", "full"} {
			v = append(v, joinedSpec{s, k})
		}
	}
	return v
}
func (s joinedSpec) name() string { return fmt.Sprintf("%s-%d-%02d", s.variant, s.base.arg, s.base.b) }
func (s joinedSpec) make() fixture {
	f := s.base.make()
	if s.variant == "original" {
		return f
	}
	g := extract(f)
	b := f.b
	rng := rand.New(rand.NewPCG(162, uint64(100*b+s.base.arg)))
	switch s.variant {
	case "low":
		// Match the original rank without using its modular progression.
		r := 2
		if b == 16 {
			r = 5
		}
		left, right := make([]int64, b*r), make([]int64, r*b)
		for i := range b {
			for j := range r {
				if i == j {
					left[i*r+j] = 1
				} else if i >= r {
					left[i*r+j] = 1 + rng.Int64N(4)
				}
			}
		}
		for i := range r {
			for j := range b {
				v := int64(1)
				if j == i && j > 0 {
					v += 4
				}
				if j >= r {
					v = 1 + rng.Int64N(6)
				}
				right[i*b+j] = v
			}
		}
		stageProduct(g.Patterns, left, right, r, b, b)
	case "full":
		for i := range g.Patterns {
			g.Patterns[i] = 1 + rng.Int64N(127)
		}
		g.Patterns[0] = 1
	case "scales":
		for i := range g.Blocks {
			g.Blocks[i].Scale = 2 + rng.Int64N(103)
		}
	default:
		panic("unknown joined variant")
	}
	for _, e := range g.Blocks {
		for i := range b {
			for j := range b {
				v := g.Patterns[i*b+j]
				if v < 1 || v > 127 || e.Scale < 2 || e.Scale > 104 {
					panic("unexpected coefficient")
				}
				f.data[(e.Row*b+i)*f.m+e.Col*b+j] = v * e.Scale
			}
		}
	}
	if int64(f.m)*127*104*15 > 1<<53 {
		panic("FP64 row bound")
	}
	f.exact64 = true
	return f
}

func stageProduct(dst, a, x []int64, inner, outer, n int) {
	for i := range outer {
		row := a[i*inner:][:inner]
		if n == 1 {
			z := row[0] * x[0]
			for j := 1; j < inner; j++ {
				z += row[j] * x[j]
			}
			dst[i] = z
			continue
		}
		if n == 4 {
			var a, b, c, d int64
			for j, v := range row {
				y := x[j*4:][:4]
				a += v * y[0]
				b += v * y[1]
				c += v * y[2]
				d += v * y[3]
			}
			out := dst[i*4:][:4]
			out[0], out[1], out[2], out[3] = a, b, c, d
			continue
		}
		for q := range n {
			z := row[0] * x[q]
			for j := 1; j < inner; j++ {
				z += row[j] * x[j*n+q]
			}
			dst[i*n+q] = z
		}
	}
}

// A nonzero square block graph, one repeated kernel and no maps.
// This independent CSR implementation also handles a full-rank kernel.
type bridge struct {
	N, b, r            int
	next, col          []int
	value, left, right []int64
}

func newBridge(g blockstar.Grid) *bridge {
	b := g.Width
	if g.Height != b || g.Rows != g.Cols || len(g.Patterns) != b*b {
		panic("joined grid")
	}
	k := g.Rows / b
	p := &bridge{N: k, b: b, r: b, next: make([]int, k+1), col: make([]int, len(g.Blocks)), value: make([]int64, len(g.Blocks))}
	seen := make([]bool, k)
	prev := -1
	for i, e := range g.Blocks {
		if e.Row < prev || e.Input != 0 || e.Output != 0 || e.Kind != 0 || e.Scale <= 1 {
			panic("joined order or scale")
		}
		prev = e.Row
		p.next[e.Row+1]++
		seen[e.Col] = true
		p.col[i] = e.Col
		p.value[i] = e.Scale
	}
	for i := range k {
		if !seen[i] || p.next[i+1] == 0 {
			panic("empty joined endpoint")
		}
		p.next[i+1] += p.next[i]
	}
	return p
}

func (p *bridge) bytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.next)+cap(p.col))*uint64(unsafe.Sizeof(int(0))) + 8*uint64(cap(p.value)+cap(p.left)+cap(p.right))
}
func (p *bridge) merge(i int, out, x []int64, n int) {
	w := p.r * n
	start := p.next[i]
	j := p.col[start]
	t := p.value[start]
	for q, v := range x[j*w:][:w] {
		out[q] = t * v
	}
	for e := start + 1; e < p.next[i+1]; e++ {
		j := p.col[e]
		t := p.value[e]
		for q, v := range x[j*w:][:w] {
			out[q] += t * v
		}
	}
}
func (p *bridge) mul(out, x, work []int64, n int) {
	b, r := p.b, p.r
	if p.right != nil {
		for j := range p.N {
			stageProduct(work[j*r*n:][:r*n], p.right, x[j*b*n:][:b*n], b, r, n)
		}
		x = work[:p.N*r*n]
		work = work[p.N*r*n:]
	}
	mid := work[:r*n]
	for i := range p.N {
		p.merge(i, mid, x, n)
		stageProduct(out[i*b*n:][:b*n], p.left, mid, r, b, n)
	}
}

func bridgePlan(g blockstar.Grid, split bool) plan {
	p := newBridge(g)
	b, k, e := p.b, p.N, len(p.col)
	p.left = append([]int64(nil), g.Patterns...)
	words := b
	muls, adds := k*b*b+b*e, k*b*(b-1)+b*(e-k)
	if split {
		f, r, err := blockstar.SplitRows(g.Patterns, b, b)
		if err != nil || len(f.Factors) != 2 {
			panic("thin kernel missing")
		}
		// No formula or planted basis is assumed here.
		p.r, p.right, p.left = r, f.Factors[0], f.Factors[1]
		words = r * (k + 1)
		muls, adds = 2*b*r*k+r*e, (2*b*r-r-b)*k+r*(e-k)
	}
	return plan{mul: p.mul, words: words, bytes: p.bytes(), mulCount: muls, addCount: adds}
}
func chainPlan(g blockstar.Grid) (plan, blockstar.StagePlan, int) {
	f, r, err := blockstar.SplitRows(g.Patterns, g.Height, g.Width)
	if err != nil {
		panic(err)
	}
	p, s, err := g.CompileStages([]blockstar.Chain{f}, blockstar.StageOptions{})
	if err != nil {
		panic(err)
	}
	return plan{
		mul: func(y, x, w []int64, n int) {
			if err := p.Mul(y, x, n, w); err != nil {
				panic(err)
			}
		},
		words: p.WorkLen(1), bytes: p.RetainedBytes(),
		mulCount: int(s.Multiplies), addCount: int(s.Additions),
	}, s, r
}
