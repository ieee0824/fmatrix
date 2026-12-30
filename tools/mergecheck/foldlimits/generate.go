package main

import "math/big"

// rank2 eliminates the actual columns. Keeping at most one pivot per
// physical row bounds the amount of work even in the largest example.
func rank2(a columns) int {
	basis := make([]*big.Int, len(a[0]))
	rank := 0
	for _, col := range a {
		var v big.Int
		for i, z := range col {
			if z&1 != 0 {
				v.SetBit(&v, i, 1)
			}
		}
		for v.Sign() != 0 {
			p := v.BitLen() - 1
			if basis[p] == nil {
				basis[p] = new(big.Int).Set(&v)
				rank++
				break
			}
			v.Xor(&v, basis[p])
		}
		if rank == len(basis) {
			break
		}
	}
	return rank
}

// Each k-column window aligned on a multiple of k separates all rows.
// The diagonal perturbation makes the first half invertible modulo 2.
func copies(m, pulse int) (columns, columns) {
	k := 1
	for (1 << k) < m {
		k *= 2
	}
	a := make(columns, 2*m)
	x := make([]int64, 2*m)
	for j := 0; j < m; j++ {
		col := make([]int64, m)
		for i := range col {
			col[i] = 2 + 2*int64((i>>(j%k))&1)
		}
		col[j]++
		a[j], a[j+m] = col, col
		x[j], x[j+m] = 1, -1
	}
	x[0] += int64(pulse)
	return a, columns{x}
}

type edge struct {
	black, white int
	left, right  int
	sign         int64
}

// The seed is reset for every size and pulse. The 32-bit wrap in the
// generator is intentional. Numerical matrix products do not overflow.
func torus(side, pulse int) (columns, columns) {
	state := uint32(4723)
	draw := func() uint32 {
		state += 0x6D2B79F5
		v := state
		v = (v ^ (v >> 15)) * (v | 1)
		v ^= v + (v^(v>>7))*(v|61)
		return v ^ (v >> 14)
	}
	id := func(x, y int) int {
		return (x+side)%side + side*((y+side)%side)
	}
	n := side * side
	m, q := n/2, 2*n
	edges := make([]edge, 0, q)
	atWhite := make([][]int, n)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			if (x+y)%2 != 0 {
				continue
			}
			a, b, c, d := id(x, y), id(x, y-1), id(x-1, y), id(x-1, y-1)
			for _, e := range []edge{
				{a, id(x+1, y), a, b, 1},
				{a, id(x, y+1), c, a, 1},
				{a, id(x-1, y), d, c, 1},
				{a, id(x, y-1), b, d, -1},
			} {
				atWhite[e.white] = append(atWhite[e.white], len(edges))
				edges = append(edges, e)
			}
		}
	}
	white := make([]int, 0, q)
	for _, star := range atWhite {
		white = append(white, star...)
	}
	a := make(columns, 2*q)
	for j := range edges {
		a[j] = make([]int64, m)
	}
	h := make([]int64, n)
	for i := 0; i < m; i++ {
		for f := range h {
			h[f] = int64(draw() >> 31)
		}
		for j, e := range edges {
			base := int64(2)
			if e.sign < 0 {
				base = -6
			}
			a[j][i] = e.sign * (base + h[e.left] - h[e.right])
		}
	}
	for j, k := range white {
		a[q+j] = a[k]
	}
	x := make(columns, 16)
	t := make([]int64, n)
	for r := range x {
		for j := range t {
			t[j] = 1 + int64(draw()>>30)
		}
		v := make([]int64, 2*q)
		for j, e := range edges {
			v[j] = e.sign
			if r%2 == 0 {
				v[j] *= t[e.black]
			}
		}
		for j, k := range white {
			e := edges[k]
			v[q+j] = e.sign
			if r%2 == 1 {
				v[q+j] *= t[e.white]
			}
		}
		v[0] += int64(pulse)
		x[r] = v
	}
	return a, x
}
