package main

import (
	"fmatrix/blockstar"
	"unsafe"
)

// Recognize two interleaved progressions in row zero of the repeated
// kernel. A constant increment per output row, changes in the odd
// columns and a few individual exceptions are permitted. No parameter
// of the original coefficient generator is supplied to this builder.
type progression struct {
	*bridge
	bias, step         int64
	odd                bool
	points             []int
	jumps, corrections []change
}
type change struct {
	row, id int
	scale   int64
}

func detectProgression(g blockstar.Grid) *progression {
	b, t := g.Width, g.Patterns
	if b < 4 || b%2 != 0 || len(t) != b*b || t[0] != 1 {
		return nil
	}
	for _, v := range t {
		if v < 1 || v > 127 {
			return nil
		}
	}
	p := &progression{bridge: newBridge(g), bias: t[1] - 1, step: t[b] - 1}
	if p.step <= 1 || p.bias <= 1 {
		return nil
	}
	for q, v := range t[:b] {
		if v != 1+int64(q/2)+int64(q%2)*p.bias {
			return nil
		}
	}
	var odd int64
	for i := range b {
		// Choose the most frequent remaining offset on odd columns.
		counts := make(map[int64]int)
		best := 0
		var val int64
		for j := 1; j < b; j += 2 {
			x := t[b*i+j] - t[j] - int64(i)*p.step
			counts[x]++
			if counts[x] > best {
				best = counts[x]
				val = x
			}
		}
		if val != odd {
			p.jumps = append(p.jumps, change{i, 2, val - odd})
			odd = val
		}
		for j := range b {
			x := t[b*i+j] - t[j] - int64(i)*p.step - int64(j%2)*odd
			if x == 0 {
				continue
			}
			id := 0
			for id < len(p.points) && p.points[id] != j {
				id++
			}
			if id == len(p.points) {
				p.points = append(p.points, j)
			}
			p.corrections = append(p.corrections, change{i, id, x})
		}
	}
	p.odd = len(p.jumps) > 0
	p.r = 2 + len(p.points)
	if p.odd {
		p.r++
	}
	if p.r >= b {
		return nil
	}
	for j := range p.corrections {
		p.corrections[j].id += p.r - len(p.points)
	}
	// Verify the executed formula on every basis vector. All
	// coefficients in these small controls fit signed int64.
	x, z, y := make([]int64, b), make([]int64, p.r), make([]int64, b)
	for j := range b {
		x[j] = 1
		p.encode(z, x, 1)
		p.decode(y, z, 1)
		x[j] = 0
		for i, v := range y {
			if v != t[i*b+j] {
				panic("progression mismatch")
			}
		}
	}
	return p
}

func (p *progression) encode(z, x []int64, n int) {
	for q := range n {
		var odd, s, w int64
		for j := p.b - 2; j >= 0; j -= 2 {
			a, b := x[j*n+q], x[(j+1)*n+q]
			s += a + b
			odd += b
			w += s
		}
		z[q] = w + p.bias*odd
		z[n+q] = s
		if p.odd {
			z[2*n+q] = odd
		}
		for j, k := range p.points {
			z[(p.r-len(p.points)+j)*n+q] = x[k*n+q]
		}
	}
}
func (p *progression) decode(y, z []int64, n int) {
	for q := range n {
		acc, delta := z[q], p.step*z[n+q]
		a := 0
		y[q] = acc
		for i := 1; i < p.b; i++ {
			acc += delta
			if a < len(p.jumps) && p.jumps[a].row == i {
				acc += p.jumps[a].scale * z[2*n+q]
				a++
			}
			y[i*n+q] = acc
		}
		// Point corrections must not enter the next running sum.
		for _, e := range p.corrections {
			y[e.row*n+q] += e.scale * z[e.id*n+q]
		}
	}
}

func (p *progression) mul(y, x, w []int64, n int) {
	b, r := p.b*n, p.r*n
	mid := w[p.N*r:][:r]
	for j := range p.N {
		p.encode(w[j*r:][:r], x[j*b:][:b], n)
	}
	for i := range p.N {
		p.merge(i, mid, w, n)
		p.decode(y[i*b:][:b], mid, n)
	}
}

func progressionPlan(g blockstar.Grid) plan {
	p := detectProgression(g)
	if p == nil {
		panic("no interleaved progression")
	}
	k, e, b, r := p.N, len(p.col), p.b, p.r
	h := len(p.jumps) + len(p.corrections)
	bytes := p.bytes() + uint64(unsafe.Sizeof(*p)) +
		uint64(cap(p.points))*uint64(unsafe.Sizeof(int(0))) +
		uint64(cap(p.jumps)+cap(p.corrections))*uint64(unsafe.Sizeof(change{}))
	return plan{mul: p.mul, words: (k + 1) * r, bytes: bytes,
		mulCount: (2+h)*k + r*e, addCount: (3*b-3+h)*k + r*(e-k)}
}
