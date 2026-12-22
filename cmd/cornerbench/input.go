package main

import (
	"fmatrix/internal/fixture"
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"strconv"
	"strings"
)

type problem struct {
	spec    string
	m, k, n int
	a, b    []int32
	gaps    *fixture.Gaps
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Create one matrix with prescribed mixed-difference degrees. Each
// row is a source when !flip. Otherwise each column is a source.
// With square input, the pattern is a permutation modulo 2.
func generated(mode string, owners, k int, flip bool, r *rand.Rand) []int32 {
	out := make([]int32, owners*k)
	loc := func(i, u int) int {
		if flip {
			return u*owners + i
		}
		return i*k + u
	}
	if mode == "odd" || mode == "random" {
		for i := range owners {
			for t := range k {
				var v int32
				if mode == "odd" {
					v = int32(7 + 2*i + 2*t + 2*min(i, t))
				} else {
					v = int32(r.IntN(31) - 15)
				}
				out[loc(i, t)] = v
			}
		}
		return out
	}
	if mode == "sharp" {
		h := int(math.Sqrt(float64(k)))
		if h*h != k || owners != h+1 || h < 2 {
			panic("sharp expects (h+1) by h^2 by (h+1)")
		}
		for t := 0; t < k; t++ {
			out[loc(0, t)] = int32(t + 1)
		}
		for i := 1; i < owners; i++ {
			for t := range k {
				out[loc(i, t)] = out[loc(i-1, t)]
				if t >= i {
					out[loc(i, t)]++
				}
			}
		}
		return out
	}
	if k != owners {
		panic("degree fixtures must be square")
	}
	q := k
	h := int(math.Sqrt(float64(q)))
	if mode == "blocks" || mode == "shuffle" {
		if h*h != q {
			panic("block fixtures use square-number dimensions")
		}
		for i := range q {
			for t := i / h * h; t < i/h*h+h; t++ {
				x := int32(2 + 2*r.IntN(2))
				if t == i {
					x = 1
				}
				j := t
				if mode == "shuffle" {
					j = t%h*h + t/h
				}
				out[loc(i, j)] = x
			}
		}
		accumulate(out, q)
		return out
	}
	if h*h != q && (mode == "skew" || mode == "spread") {
		panic("skew and spread use square-number dimensions")
	}
	// Pick h heavy owners, including owner zero. A uniformly
	// shuffled independent permutation picks one odd entry per owner.
	perm := r.Perm(q)
	rank := r.Perm(q - 1)
	support := make([]int, q)
	for t := range q {
		support[t] = t
	}
	for i := range q {
		d := 1
		marked := i == 0 || rank[i-1] < h-1
		switch mode {
		case "skew":
			if marked {
				d = q
			}
		case "spread":
			d = h
			if !marked {
				d++
			}
		case "levels":
			d = min(q, 1<<r.IntN(bits.Len(uint(q))))
			if i == 0 {
				d = q
			}
		case "one":
		default:
			panic("unknown degree distribution " + mode)
		}
		// Sample a subset without replacement using a partial shuffle.
		// Ensure the odd position is included even when d=1.
		for j := range d {
			v := j + r.IntN(q-j)
			support[j], support[v] = support[v], support[j]
		}
		pos := perm[i]
		for _, t := range support[:d] {
			out[loc(i, t)] = int32(2 + 2*r.IntN(2))
		}
		if out[loc(i, pos)] == 0 {
			out[loc(i, support[0])] = 0
		}
		out[loc(i, pos)] = 1
	}
	accumulate(out, q)
	return out
}

func accumulate(out []int32, q int) {
	for i := range q {
		var v int32
		for j := range q {
			p := i*q + j
			v += out[p]
			out[p] = v
			if i > 0 {
				out[p] += out[p-q]
			}
		}
	}
}

func load(spec string, seed uint64) *problem {
	mode, shape, ok := strings.Cut(spec, ":")
	if !ok {
		panic("expected family:mxkxn")
	}
	parts := strings.Split(shape, "x")
	if len(parts) != 3 {
		panic("expected three dimensions")
	}
	dims := [3]int{}
	for i, s := range parts {
		x := must(strconv.Atoi(s))
		if x < 1 || x > math.MaxInt32 {
			panic("bad dimension")
		}
		dims[i] = x
	}
	m, k, n := dims[0], dims[1], dims[2]
	if m > math.MaxInt/k || k > math.MaxInt/n || m > math.MaxInt/n {
		panic("matrix too large")
	}
	p := &problem{spec: spec, m: m, k: k, n: n}
	if cut, ok := strings.CutPrefix(mode, "gaps"); ok {
		g := must(fixture.CollegeGaps(m, k, n, must(strconv.Atoi(cut))))
		p.gaps = &g
		p.a, p.b = g.Matrices()
	} else {
		// The dense inputs are signed 32-bit. A cumulative value for
		// the generated nonnegative fixtures is bounded by 4*q*q.
		if mode == "odd" && int64(max(m, n, k))*6+1 > math.MaxInt32 ||
			mode != "random" && mode != "odd" && int64(k) > math.MaxInt32/(4*int64(k)) {
			panic(fmt.Sprintf("32-bit generation out of range: %s", spec))
		}
		p.a = generated(mode, m, k, false, rand.New(rand.NewPCG(seed, 170)))
		p.b = generated(mode, n, k, true, rand.New(rand.NewPCG(seed, 181)))
	}
	return p
}
