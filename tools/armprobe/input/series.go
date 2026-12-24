package main

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"fmatrix/corner"
)

// One suite holds one immutable A and eight distinct B operands.
// Two draws per width separate shape effects from a single schedule.
// The large sparse-time cases have independent endpoint-weighted answers.
func series(family string) []pair {
	var m, k, width, span, breaks, stride int
	var cols [4]int
	switch family {
	case "series-rect":
		m, k, width, span, breaks, stride = 193, 503, 503, 503, 12, 1
		cols = [4]int{1, 7, 31, 43}
	case "series-noise":
		m, k = 64, 193
		cols = [4]int{1, 4, 17, 63}
	case "series-burst":
		m, k, width, span, breaks, stride = 257, 4091, 4091, 503, 96, 1
		cols = [4]int{1, 4, 13, 29}
	case "series-tall":
		m, k, width, span, breaks, stride = 1021, 32767, 257, 257, 16, 127
		cols = [4]int{1, 4, 16, 32}
	case "series-wide":
		m, k, width, span, breaks, stride = 79, 1031, 1031, 1031, 24, 1
		cols = [4]int{31, 97, 211, 419}
	default:
		panic("unknown input series")
	}
	noise := func(r *rand.Rand, count int) []int32 {
		x := make([]int32, count)
		for i := range x {
			x[i] = int32(r.IntN(31) - 15)
		}
		return x
	}
	marks := func(r *rand.Rand, owners, length, count int, left bool) []corner.Entry {
		var out []corner.Entry
		for id := range owners {
			var last int64
			for j := range count {
				start, stop := j*length/count, (j+1)*length/count
				t := int32((start + r.IntN(stop-start)) * stride)
				v := int64(1+2*r.IntN(5)) * int64(1-2*((id+j)%2))
				x := corner.Entry{Row: int32(id), Col: t, Value: v - last}
				if !left {
					x.Row, x.Col = x.Col, x.Row
				}
				out = append(out, x)
				last = v
			}
		}
		return out
	}
	r := rand.New(rand.NewPCG(0x712857, uint64(m)))
	var lhs []int32
	var e []corner.Entry
	if family == "series-noise" {
		lhs = noise(r, m*k)
	} else {
		e = marks(r, m, span, breaks, true)
	}
	var out []pair
	for i, n := range cols {
		for v := range 2 {
			r = rand.New(rand.NewPCG(uint64(n)*853+uint64(v), uint64(k)))
			name := fmt.Sprintf("%s-n%d-%d", family, n, v)
			p := pair{name: name, m: m, k: k, n: n}
			switch family {
			case "series-noise":
				p.x, p.y = lhs, noise(r, k*n)
			case "series-rect":
				p = fromMarks(name, m, k, n, e, marks(r, n, width, breaks, false))
			default:
				p.e = e
				rightBreaks := breaks
				if family == "series-burst" {
					rightBreaks = 5
				}
				p.f = marks(r, n, width, rightBreaks, false)
				p.closed = timeline(p)
			}
			if i+v > 0 && (!slices.Equal(p.x, out[0].x) || !slices.Equal(p.e, out[0].e)) {
				panic("left changed")
			}
			if v == 1 && slices.Equal(out[len(out)-1].f, p.f) && slices.Equal(out[len(out)-1].y, p.y) {
				panic("right unchanged")
			}
			out = append(out, p)
		}
	}
	return out
}
