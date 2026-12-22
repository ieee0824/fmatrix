package main

import (
	"math/rand/v2"
	"slices"
	"strconv"
)

// Each inner coordinate includes the diagonal and d-1 other isolated
// positions on a cycle. Removing one mandatory gap per selected point
// gives an ordinary sample without replacement. The two samples are
// independent and receive no special treatment in the multiplication.
func (p *problem) pulse(suffix string, rng *rand.Rand) {
	d, err := strconv.Atoi(suffix)
	q := p.m
	if err != nil || d < 1 || d > q/2 || p.k != q || p.n != q || int64(2*d+1)*int64(2*d+1)+int64(q-1)*4 > 1<<24 {
		panic("require pulseD:q with 1<=2D<=q and exact FP32 integer products")
	}
	for side, mat := range [][]float32{p.a, p.b} {
		for j := range mat {
			mat[j] = 1
		}
		for t := range q {
			put := func(i int, x float32) {
				if side == 0 {
					mat[i*q+t] = x
				} else {
					mat[t*q+i] = x
				}
			}
			put(t, float32(2*d+1))
			if d == 1 {
				continue
			}
			choose := rng.Perm(q - d - 1)[:d-1]
			slices.Sort(choose)
			for j, u := range choose {
				put((t+u+j+2)%q, 2)
			}
		}
	}
}

// Independent exact check using A=J+L, B=J+R. Compute the two sums
// and the product of sparse deviations in row-major dense storage.
// All terms are nonnegative integers. Only used for verification.
func (p problem) pulseReference() reference {
	q := p.k
	l, r := make([]float32, q), make([]float32, q)
	v := make([]float32, len(p.c))
	right := make([]int, 0, q)
	for t := range q {
		right = right[:0]
		for j, x := range p.b[t*q : (t+1)*q] {
			if x != 1 {
				r[j] += x - 1
				right = append(right, j)
			}
		}
		for i := range q {
			d := p.a[i*q+t] - 1
			if d == 0 {
				continue
			}
			l[i] += d
			for _, j := range right {
				v[i*q+j] += d * (p.b[t*q+j] - 1)
			}
		}
	}
	for i, x := range l {
		for j, y := range r {
			v[i*q+j] += float32(q) + x + y
		}
	}
	return reference{events: v}
}
