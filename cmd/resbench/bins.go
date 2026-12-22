package main

import (
	"fmatrix/internal/fixture"
	"math/bits"
	"strconv"
	"strings"
)

// Use one feature per vertex and one observation per fixed-size bin.
// A feature is +1 when present in that bin and -1 otherwise. Multiple
// appearances within a bin are equivalent to one appearance.
func (p *problem) presence(suffix string) {
	width, point, ok := strings.Cut(suffix, "-")
	g, err := strconv.Atoi(width)
	cut, e := strconv.Atoi(point)
	if !ok || err != nil || e != nil || g <= 0 || g > 59835/max(p.m, p.n) {
		panic("use binsW-CUT:mx1899xn")
	}
	w, err := fixture.College(p.m*g, p.k, p.n*g, cut)
	if err != nil {
		panic(err)
	}
	p.expandBins(&w)
}

func (p *problem) expandBins(w *fixture.Windows) {
	p.bins = w
	m, k, n := p.m, p.k, p.n
	p.a, p.b = make([]float32, m*k), make([]float32, k*n)
	for i := range p.a {
		p.a[i] = -1
	}
	for i := range p.b {
		p.b[i] = -1
	}
	g := len(w.Earlier) / m
	for i, t := range w.Earlier {
		p.a[(i/g)*k+t] = 1
	}
	for j, t := range w.Later {
		p.b[t*n+j/g] = 1
	}
}

// Independent check from event indices. Hamming distance on a
// presence bitmap, including unused features, determines every dot.
func (p problem) binReference() reference {
	words := (p.k + 63) / 64
	g := len(p.bins.Earlier) / p.m
	pack := func(x []int) []uint64 {
		data := make([]uint64, len(x)/g*words)
		for i, t := range x {
			data[i/g*words+t/64] |= 1 << (t & 63)
		}
		return data
	}
	a, b := pack(p.bins.Earlier), pack(p.bins.Later)
	v := make([]float32, p.m*p.n)
	for i := range p.m {
		r := a[i*words : (i+1)*words]
		for j := range p.n {
			s := b[j*words : (j+1)*words]
			h := 0
			for t, z := range r {
				h += bits.OnesCount64(z ^ s[t])
			}
			v[i*p.n+j] = float32(p.k - 2*h)
		}
	}
	return reference{events: v}
}

// Conventional sparse intersection on only the +1 indices. Build
// from the very same dense matrices as the other product kernels.
type incidence struct {
	offset []uint32
	index  []uint16
}

func positives(x []float32, h, w int) incidence {
	if w > 1<<16 {
		panic("16-bit column limit")
	}
	off := make([]uint32, h+1)
	cols := make([]uint16, 0, 4*h)
	for i := range h {
		for j, v := range x[i*w : (i+1)*w] {
			switch v {
			case -1:
			case 1:
				cols = append(cols, uint16(j))
			default:
				panic("presence features must be signs")
			}
		}
		off[i+1] = uint32(len(cols))
	}
	return incidence{off, cols}
}

func (s incidence) row(i int) []uint16 { return s.index[s.offset[i]:s.offset[i+1]] }

type intersection struct {
	a, b incidence
	bias []float32
}

func prepareSets(a, b []float32, m, k, n int) intersection {
	x := intersection{positives(a, m, k), positives(b, k, n), make([]float32, n)}
	for j := range x.bias {
		x.bias[j] = float32(k)
	}
	for _, j := range x.b.index {
		x.bias[j] -= 2
	}
	return x
}

var shiftRow = func(dst, base []float32, delta float32) {
	for i, v := range base {
		dst[i] = v + delta
	}
}

// k - 2*(#left + #right) + 4*(#both). Bias can be reconstructed
// from B alone and contains no result involving the left operand.
func (x intersection) mul(c []float32) {
	n := len(x.bias)
	for i := range len(x.a.offset) - 1 {
		row := c[i*n : (i+1)*n]
		tags := x.a.row(i)
		shiftRow(row, x.bias, -2*float32(len(tags)))
		for _, t := range tags {
			for _, j := range x.b.row(int(t)) {
				row[j] += 4
			}
		}
	}
}

func (e *experiment) compareSets() {
	if !e.want("sets", "sets-first") {
		return
	}
	m, k, n := e.m, e.k, e.n
	build := func() intersection { return prepareSets(e.a, e.b, m, k, n) }
	x := build()
	s := info{bytes: int64(4*(m+k+2+n) + 2*(len(x.a.index)+len(x.b.index))), grid: "true", left: len(x.a.index), right: len(x.b.index)}
	s.retained = s.bytes + int64(2*(cap(x.a.index)+cap(x.b.index)-s.left-s.right))
	s.adds = int64(m * n)
	for _, t := range x.a.index {
		s.adds += int64(len(x.b.row(int(t))))
	}
	e.add("sets", func() { x.mul(e.c) }, s, 0)
	if e.want("sets-first") {
		timed := func() { build().mul(e.c) }
		e.add("sets-first", timed, s, batchCap(timed))
	}
}
