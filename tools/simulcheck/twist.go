package main

import (
	"math/rand/v2"

	"fmatrix/internal/benchpair"
)

// Draw in the same order as the earlier studies. The integer
// reference is safe for these depths even on a 32-bit host.
func drawParts(c rectCase) *rowData {
	return drawTritProduct(c, twistMax)
}

func drawTritProduct(c rectCase, depthLimit int) *rowData {
	r := drawTritSource(c, depthLimit)
	r.reference()
	return r
}
func drawTritSource(c rectCase, depthLimit int) *rowData {
	if c.m < 1 || c.k < 1 || c.k > depthLimit || c.n < 1 {
		panic("sectioned input")
	}
	rng := rand.New(rand.NewPCG(c.seed, uint64(c.k)))
	draw := func(n int) []int8 {
		v := make([]int8, n)
		for i := range v {
			v[i] = int8(rng.IntN(3) - 1)
		}
		return v
	}
	r := &rowData{m: c.m, k: c.k, n: c.n, a: draw(c.m * c.k)}
	for j := range r.b {
		r.b[j] = draw(c.k * c.n)
	}
	return r
}

type twistPlan struct {
	m, k, h int
	parts   []segment
	code    [benchpair.Changes][]byte
	packed  [benchpair.Changes][]float32
	chain   bool
	raw     []float32
	good    []int32
}
type twistStats struct {
	sections, blocks, alerts, bad, recovered, dots int
	macs                                           int64
	fallback                                       bool
}

func (r *rowData) twistPlan(chain bool) *twistPlan {
	if r.n <= 0 || r.n%5 != 0 {
		panic("five-column sections")
	}
	p := &twistPlan{m: r.m, k: r.k, h: r.n / 5, chain: chain, parts: segments(r.a, r.m, r.k, twistDepth)}
	p.raw = make([]float32, len(p.parts)*r.m*2*p.h)
	p.good = make([]int32, p.h)
	var table [243][2]float32
	for i := range table {
		var x [5]int32
		for j, y := range tritTable[i] {
			x[j] = int32(y)
		}
		z := twistEncode(x, chain)
		table[i] = [2]float32{float32(z[0]) * scaledUnit, float32(z[1]) * scaledUnit}
	}
	for j, b := range r.b {
		p.code[j] = fifthCodes(b, r.k, r.n)
		v := make([]float32, 2*p.h*r.k)
		for i, index := range p.code[j] {
			off := (i/p.h)*2*p.h + i%p.h
			v[off], v[off+p.h] = table[index][0], table[index][1]
		}
		p.packed[j] = v
	}
	return p
}

func (p *twistPlan) tail(dst []float32, src [][]float32, col int) bool {
	var z twistCode
	for _, v := range src {
		next, ok := twistRead(v[col], v[p.h+col])
		if !ok || !next.fast(p.chain) {
			return false
		}
		z[0] += next[0]
		z[1] += next[1]
	}
	for j, y := range z.decode(p.chain) {
		dst[j*p.h+col] = float32(y)
	}
	return true
}

func (p *twistPlan) direct(j, col, begin, end int, a []float32) (s [5]int32) {
	for i := begin; i < end; i++ {
		r := &tritTable[p.code[j][i*p.h+col]]
		for d, y := range r {
			s[d] += int32(y) * int32(a[i])
		}
	}
	return
}

// Checking every segment again is confined to suspicious lanes.
// The wider 341 limit permits three certified remainders to be summed.
func (p *twistPlan) repair(row, j int, dst, a []float32, src [][]float32, whole bool, st *twistStats) {
	for col, flag := range p.good {
		if flag != 0 {
			continue
		}
		st.alerts++
		var acc [5]int32
		accepted := true
		for i, v := range src {
			part := p.parts[i]
			z, finite := twistRead(v[col], v[p.h+col])
			if !finite {
				st.bad++
			}
			if whole {
				continue
			}
			var x [5]int32
			if finite && z.check(part.weights[row], p.chain) {
				x = z.decode(p.chain)
			} else {
				accepted = false
				x = p.direct(j, col, part.begin, part.end, a)
				st.dots += 5
				st.macs += int64(part.end-part.begin) * 5
			}
			for d, y := range x {
				acc[d] += y
			}
		}
		if whole {
			acc = p.direct(j, col, 0, p.k, a)
			st.macs += int64(p.k) * 5
			st.dots += 5
		} else if accepted {
			st.recovered++
		}
		for d, y := range acc {
			dst[d*p.h+col] = float32(y)
		}
	}
}
