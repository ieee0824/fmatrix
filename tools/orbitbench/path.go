package main

import (
	"errors"
	"unsafe"
)

var (
	pathErrShape = errors.New("path: invalid shape")
	pathErrWork  = errors.New("path: insufficient workspace")
)

// The sparse residual uses row ends and zero-based physical column
// numbers. A nil end array denotes a completely dense residual.
type pathPlan struct {
	m, k        int
	row, column []pathStep
	end, index  []int32
	value       []int64
	patch       []pathFix
}

// Multiplications and additions per RHS. As in orbit.Plan, even a
// multiplication by one and addition to an empty sum are counted.
func (p *pathPlan) Operations() (int, int) {
	t := len(p.value) + len(p.patch)
	return t, t + len(p.row) + len(p.column)
}

func (p *pathPlan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) +
		uint64(unsafe.Sizeof(pathStep{}))*uint64(cap(p.row)+cap(p.column)) +
		uint64(unsafe.Sizeof(pathFix{}))*uint64(cap(p.patch)) +
		4*uint64(cap(p.index)+cap(p.end)) + 8*uint64(cap(p.value))
}

func (p *pathPlan) WorkLen(n int) int {
	if p == nil || min(p.m, p.k, n) < 1 || n > pathLimit/max(p.m, p.k) {
		return 0
	}
	if len(p.patch) == 0 {
		return n * p.k
	}
	return n * (p.m + p.k)
}

// Mul overwrites y, including empty rows. Input and output may overlap.
// Work must be separate. All arithmetic uses the low 64 bits.
func (p *pathPlan) Mul(y, x []int64, n int, w []int64) error {
	need := p.WorkLen(n)
	if need == 0 || len(x) != p.k*n || len(y) != p.m*n {
		return pathErrShape
	}
	if len(w) < need {
		return pathErrWork
	}
	input := w[:len(x)]
	copy(input, x)
	pathApply(input, n, p.column)
	out := y
	if len(p.patch) > 0 {
		// The original RHS remains live until every patch has run.
		out = w[len(x):need]
	}
	switch {
	case p.end == nil:
		p.dense(out, input, n)
	case n == 1:
		p.vector(out, input)
	case n == 4:
		p.four(out, input)
	default:
		p.other(out, input, n)
	}
	pathApply(out, n, p.row)
	if len(p.patch) > 0 {
		if n == 1 {
			for _, t := range p.patch {
				out[t.i] += t.value * x[t.j]
			}
		} else {
			for _, t := range p.patch {
				a, b := out[int(t.i)*n:][:n], x[int(t.j)*n:][:n]
				for h, v := range b {
					a[h] += t.value * v
				}
			}
		}
		copy(y, out)
	}
	return nil
}

func pathApply(x []int64, n int, steps []pathStep) {
	if n == 1 {
		for _, s := range steps {
			if s.src < 0 {
				x[s.dst] -= x[^s.src]
			} else {
				x[s.dst] += x[s.src]
			}
		}
		return
	}
	for _, s := range steps {
		dst := x[int(s.dst)*n:][:n]
		src := x[int(s.source())*n:][:n]
		if s.src < 0 {
			for h, v := range src {
				dst[h] -= v
			}
		} else {
			for h, v := range src {
				dst[h] += v
			}
		}
	}
}

func (p *pathPlan) dense(y, x []int64, n int) {
	for i := range p.m {
		row := p.value[i*p.k:][:p.k]
		switch n {
		case 1:
			var sum int64
			for j, v := range row {
				sum += v * x[j]
			}
			y[i] = sum
		case 4:
			var a, b, c, d int64
			for j, v := range row {
				u := x[j*4:][:4]
				a += v * u[0]
				b += v * u[1]
				c += v * u[2]
				d += v * u[3]
			}
			t := y[i*4:][:4]
			t[0], t[1], t[2], t[3] = a, b, c, d
		default:
			dst := y[i*n:][:n]
			clear(dst)
			for j, v := range row {
				for h, u := range x[j*n:][:n] {
					dst[h] += v * u
				}
			}
		}
	}
}

func (p *pathPlan) vector(y, x []int64) {
	var start int32
	for i, end := range p.end {
		var sum int64
		for ; start < end; start++ {
			sum += p.value[start] * x[p.index[start]]
		}
		y[i] = sum
	}
}

func (p *pathPlan) four(y, x []int64) {
	var start int32
	for i, end := range p.end {
		var a, b, c, d int64
		for ; start < end; start++ {
			v := p.value[start]
			u := x[int(p.index[start])*4:][:4]
			a += v * u[0]
			b += v * u[1]
			c += v * u[2]
			d += v * u[3]
		}
		t := y[i*4:][:4]
		t[0], t[1], t[2], t[3] = a, b, c, d
	}
}

func (p *pathPlan) other(y, x []int64, n int) {
	var start int32
	for i, end := range p.end {
		dst := y[i*n:][:n]
		clear(dst)
		for ; start < end; start++ {
			v := p.value[start]
			for h, u := range x[int(p.index[start])*n:][:n] {
				dst[h] += v * u
			}
		}
	}
}
