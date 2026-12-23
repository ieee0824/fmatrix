package main

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"fmatrix/corner"
)

// Construct an oracle on the union of physical endpoints. Expand the
// actual operands A,B only on the elementary time cells, count each
// cell's duration once, and compute a conventional i,t,j product.
// This routine does not inspect prefix moments, ranks, or power factors.
func timeline(p pair) func([]int64) {
	return func(dst []int64) {
		times := []int32{0, int32(p.k)}
		for _, e := range p.e {
			times = append(times, e.Col)
		}
		for _, e := range p.f {
			times = append(times, e.Row)
		}
		slices.Sort(times)
		times = slices.Compact(times)
		bins := len(times) - 1
		x, y := make([]int64, p.m*bins), make([]int64, bins*p.n)
		for _, e := range p.e {
			at, _ := slices.BinarySearch(times, e.Col)
			x[int(e.Row)*bins+at] += e.Value
		}
		for _, e := range p.f {
			at, _ := slices.BinarySearch(times, e.Row)
			y[at*p.n+int(e.Col)] += e.Value
		}
		for _, a := range []struct {
			data []int64
			cols int
		}{{x, bins}, {y, p.n}} {
			for i := range a.data {
				if i%a.cols > 0 {
					a.data[i] += a.data[i-1]
				}
			}
			for i := a.cols; i < len(a.data); i++ {
				a.data[i] += a.data[i-a.cols]
			}
		}
		for i := range p.m {
			row := dst[i*p.n : (i+1)*p.n]
			for t := range bins {
				v := x[i*bins+t] * int64(times[t+1]-times[t])
				for j, w := range y[t*p.n : (t+1)*p.n] {
					row[j] += v * w
				}
			}
		}
	}
}

// Choices of coordinates, signs, and odd magnitudes use distinct RNGs
// so a change to one parameter cannot move the breakpoints.
func grid(m, n, amplitude, stride int, scales, holes bool, off int) pair {
	const width = 257
	lead, tail := 17, 5
	p := pair{m: m, n: n, k: lead + width*stride + tail}
	p.name = fmt.Sprintf("grid-%dx%d-v%d-s%d-g%t-z%t-j%d", m, n, amplitude, stride, scales, holes, off)
	times := rand.New(rand.NewPCG(59803, 2701))
	signs := rand.New(rand.NewPCG(123491, 1709))
	magnitudes := rand.New(rand.NewPCG(3337, 9409))
	for owner := range m + n {
		id := owner
		if owner >= m {
			id -= m
		}
		add := func(t int, delta int64) {
			if delta == 0 {
				panic("redundant transition")
			}
			if owner < m {
				p.e = append(p.e, corner.Entry{Row: int32(id), Col: int32(t), Value: delta})
			} else {
				p.f = append(p.f, corner.Entry{Row: int32(t), Col: int32(id), Value: delta})
			}
		}
		sign := int64(1 - 2*signs.IntN(2))
		if scales {
			sign <<= id % 4
		}
		var prev int64
		for b := range 16 {
			t := 16 * b
			if b != 0 {
				t += times.IntN(16)
			}
			v := sign * int64(1+2*magnitudes.IntN((amplitude+1)/2))
			if holes && b%3 == 1 {
				v = 0
			}
			add(lead+t*stride, v-prev)
			prev = v
			sign = -sign
		}
		add(lead+width*stride, -prev)
		if owner == 0 && off != 0 {
			if stride == 1 {
				panic("jitter needs stretched input")
			}
			add(lead+1, int64(off))
			add(lead+stride, -int64(off))
		}
	}
	p.closed = timeline(p)
	return p
}

func grids() []pair {
	var out []pair
	for _, v := range []int{3, 31, 511} {
		for _, s := range []bool{false, true} {
			out = append(out, grid(251, 197, v, 1, s, false, 0))
		}
	}
	for _, v := range []int{3, 31} {
		for _, holes := range []bool{false, true} {
			out = append(out, grid(251, 197, v, 1024, true, holes, 0))
		}
	}
	for _, off := range []int{1, 2, 32, 1024} {
		out = append(out, grid(251, 197, 3, 1024, true, false, off))
	}
	return out
}

func scaleEdges() []pair {
	const k = 1 << 20
	out := []pair{
		{name: "powers", m: 1, k: k, n: 1, e: []corner.Entry{{Row: 0, Col: 0, Value: 101 << 4}}, f: []corner.Entry{{Row: 0, Col: 0, Value: -101 << 7}}},
		{name: "center", m: 1, k: 6, n: 2, x: []int32{10001, 10001, 10001, -10001, -10001, -10001},
			y: []int32{10001, 10001, 10001, 10001, 10001, 10001, -10001, -10000, -10001, -10000, -10001, -10000}},
		{name: "wide-end", m: 1, k: 257, n: 1, e: []corner.Entry{{Row: 0, Col: 0, Value: 255}}, f: []corner.Entry{{Row: 0, Col: 0, Value: 255}}},
		{name: "halves", m: 1, k: 3, n: 1, x: []int32{32767, -32768, 0}, y: []int32{32767, -32768, 0}},
		{name: "wrap-pair", m: 1, k: 3, n: 1, x: []int32{32001, 32001, 32001}, y: []int32{-32001, -32001, -32001}},
	}
	return out
}
