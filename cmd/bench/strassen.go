package main

import fm "fmatrix"

// Textbook one-level Strassen for even M,K,N. Reuse all temporary
// storage and include transformations and recombination in the timing.
func (p problem) strassen() method {
	m, k, n := p.m/2, p.k/2, p.n/2
	x, y, z := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
	// Quadrants are numbered in row-major order 0,1,2,3.
	form := func(dst, src []float32, h, w, i, j int, sign float32) {
		for r := range h {
			u, v := (i/2*h+r)*2*w+i%2*w, (j/2*h+r)*2*w+j%2*w
			row := dst[r*w:][:w]
			if sign == 0 {
				copy(row, src[u:u+w])
				continue
			}
			for c, val := range src[u : u+w] {
				row[c] = val + sign*src[v+c]
			}
		}
	}
	add := func(q int, s float32) {
		for i := range m {
			a := (q/2*m+i)*2*n + q%2*n
			row := p.c[a : a+n]
			for j, v := range z[i*n : i*n+n] {
				row[j] += s * v
			}
		}
	}
	product := func(i, j int, s float32, u, v int, t float32) {
		form(x, p.a, m, k, i, j, s)
		form(y, p.b, k, n, u, v, t)
		fm.Mul(z, x, y, m, k, n)
	}
	return method{"strassen", func() {
		clear(p.c)
		product(0, 3, 1, 0, 3, 1)
		add(0, 1)
		add(3, 1)
		product(2, 3, 1, 0, 0, 0)
		add(2, 1)
		add(3, -1)
		product(0, 0, 0, 1, 3, -1)
		add(1, 1)
		add(3, 1)
		product(3, 0, 0, 2, 0, -1)
		add(0, 1)
		add(2, 1)
		product(0, 1, 1, 3, 0, 0)
		add(0, -1)
		add(1, 1)
		product(2, 0, -1, 0, 1, 1)
		add(3, 1)
		product(1, 3, -1, 2, 3, 1)
		add(0, 1)
	}, 1}
}
