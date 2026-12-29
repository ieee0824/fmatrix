package main

import "unsafe"

// Single-column and four-column row-major microkernels for both
// dense A and BSR. Each writes all its outputs. For block sparse rows
// only the first block overwrites, subsequent blocks add in place.
func tile(dst, a, x []int64, b, n int, acc bool) {
	if n == 1 {
		for i := range b {
			row := a[i*b : (i+1)*b]
			var u, v, w, z int64
			j := 0
			for ; j+3 < b; j += 4 {
				u += row[j] * x[j]
				v += row[j+1] * x[j+1]
				w += row[j+2] * x[j+2]
				z += row[j+3] * x[j+3]
			}
			q := (u + v) + (w + z)
			for ; j < b; j++ {
				q += row[j] * x[j]
			}
			if acc {
				q += dst[i]
			}
			dst[i] = q
		}
		return
	}
	if n != 4 {
		panic("benchmark width")
	}
	for i := range b {
		var u, v, w, z int64
		for j, c := range a[i*b : (i+1)*b] {
			_ = x[4*j+3]
			u += c * x[4*j]
			v += c * x[4*j+1]
			w += c * x[4*j+2]
			z += c * x[4*j+3]
		}
		d := dst[4*i : 4*i+4]
		if acc {
			u += d[0]
			v += d[1]
			w += d[2]
			z += d[3]
		}
		d[0], d[1], d[2], d[3] = u, v, w, z
	}
}

func dense(f fixture) plan {
	m, a := f.m, f.data
	return plan{mul: func(dst, x, work []int64, n int) { tile(dst, a, x, m, n, false) },
		bytes: uint64(unsafe.Sizeof(a)) + 8*uint64(cap(a)), mulCount: m * m, addCount: m * (m - 1)}
}

type bsrPlan struct {
	blocks       []int64
	starts, cols []int
	b            int
}

func bsr(f fixture) plan {
	m, b := f.m, f.b
	p := &bsrPlan{starts: make([]int, m/b+1), b: b}
	rows := 0
	for i := 0; i < m; i += b {
		for j := 0; j < m; j += b {
			nonzero := false
			for k := range b {
				for _, v := range f.data[(i+k)*m+j:][:b] {
					nonzero = nonzero || v != 0
				}
				if nonzero {
					break
				}
			}
			if !nonzero {
				continue
			}
			p.cols = append(p.cols, j)
			for k := range b {
				p.blocks = append(p.blocks, f.data[(i+k)*m+j:][:b]...)
			}
		}
		if len(p.cols) > p.starts[i/b] {
			rows += b
		}
		p.starts[i/b+1] = len(p.cols)
	}
	bytes := uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.blocks)) +
		uint64(unsafe.Sizeof(int(0)))*uint64(cap(p.cols)+cap(p.starts))
	return plan{mul: p.mul, bytes: bytes, mulCount: len(p.blocks), addCount: len(p.blocks) - rows}
}
func (p *bsrPlan) mul(dst, x, work []int64, n int) {
	b := p.b
	for i, start := range p.starts[:len(p.starts)-1] {
		out := dst[i*b*n:][:b*n]
		if start == p.starts[i+1] {
			clear(out)
		}
		for j := start; j < p.starts[i+1]; j++ {
			tile(out, p.blocks[j*b*b:][:b*b], x[n*p.cols[j]:][:b*n], b, n, j > start)
		}
	}
}

type tensor struct {
	b             int
	kernel, scale []int64
	rankOne       bool
}

// Recognize C ⊗ T in the two known Kronecker controls. Here T[0,0]
// is normalized to one. Verify this factorization from the dense input.
// When C itself has rank one, C[0,0] also equals one in our fixture.
func kron(f fixture, rankOne bool) plan {
	b, m, a := f.b, f.m, f.data
	p := &tensor{b: b, kernel: make([]int64, m), scale: make([]int64, m), rankOne: rankOne}
	if m != b*b || a[0] == 0 {
		panic("kron shape")
	}
	for i := range b {
		for j := range b {
			p.kernel[i*b+j] = a[i*m+j] / a[0]
			p.scale[i*b+j] = a[i*b*m+j*b]
		}
	}
	for i := range m {
		for j := range m {
			if p.scale[(i/b)*b+j/b]*p.kernel[(i%b)*b+j%b] != a[i*m+j] {
				panic("kron fit")
			}
		}
	}
	work := m
	muls, adds := 2*m*b, 2*m*(b-1)
	if rankOne {
		s := make([]int64, 2*b)
		for i := range b {
			s[i] = p.scale[i*b]
			s[b+i] = p.scale[i]
		}
		for i := range b {
			for j := range b {
				if p.scale[i*b+j] != s[i]*s[b+j] {
					panic("rank one")
				}
			}
		}
		p.scale = s
		work, muls, adds = 2*b, 3*m, 2*b*(b-1)
	}
	return plan{mul: p.mul, bytes: uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.kernel)+cap(p.scale)), words: work, mulCount: muls, addCount: adds}
}

func (p *tensor) mul(dst, x, tmp []int64, n int) {
	b := p.b
	r := b * n
	for i := range b {
		if p.rankOne && i > 0 {
			break
		}
		s := tmp[i*r:][:r]
		c := p.scale[i*b:][:b]
		if p.rankOne {
			c = p.scale[b:]
		}
		for j, k := range c {
			v := x[j*r:][:r]
			if j == 0 {
				for h, t := range v {
					s[h] = k * t
				}
			} else {
				for h, t := range v {
					s[h] += k * t
				}
			}
		}
		if p.rankOne {
			v := tmp[r:][:r]
			tile(v, p.kernel, s, b, n, false)
			for u, k := range p.scale[:b] {
				d := dst[u*r:][:r]
				for h, t := range v {
					d[h] = k * t
				}
			}
			return
		}
		tile(dst[i*r:][:r], p.kernel, s, b, n, false)
	}
}
