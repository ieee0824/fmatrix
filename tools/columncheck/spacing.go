package main

import (
	"fmt"
	"math/big"
)

// Widths make W=m^r <= 46656 and N=mW <= 1679616.
// All three-block observations fit int64, including on ARMv6.
// The cubic moment inequality uses big integers separately.
type spacingPlan struct {
	m, v, r, b, w, n int
}

func newSpacing(m, v, r, b int) spacingPlan {
	if m < 4 || m > 36 || v < 2 || v > 6 || v*v > m || r < 1 || r > 3 {
		panic("spacing example")
	}
	w := 1
	for range r {
		w *= m
	}
	n := m * w
	if b < (n+v-1)/v || b > (n-w+1)/(v-1) {
		panic("spacing multiplier")
	}
	return spacingPlan{m, v, r, b, w, n}
}

func spacingExamples() []spacingPlan {
	var out []spacingPlan
	for t := 2; t <= 6; t++ {
		m := t * t
		for v := 2; v <= t; v++ {
			w := 1
			for r := 1; r <= 3; r++ {
				w *= m
				lo, hi := (m*w+v-1)/v, (m*w-w+1)/(v-1)
				out = append(out, newSpacing(m, v, r, lo), newSpacing(m, v, r, hi))
			}
		}
	}
	return append(out, newSpacing(9, 3, 2, 264), newSpacing(16, 2, 1, 204), newSpacing(7, 2, 2, 175))
}

func (p spacingPlan) coeff() ([]int64, []int64) {
	var c, weights []int64
	b := int64(p.b)
	for i, count := range [3]int{p.r + 1, p.r, p.r + 1} {
		mul := int64(1)
		if i == 1 {
			mul = int64(p.v)
		}
		for range count {
			c = append(c, mul)
			weights = append(weights, mul*[3]int64{1, b, b * b}[i])
			mul *= int64(p.m)
		}
	}
	return c, weights
}

// Read the highest block before the first two. In general b*b need
// not be a multiple of b*v, but the first two blocks sum to < b*b.
func (p spacingPlan) decode(y int64) []int {
	b, v, m := int64(p.b), int64(p.v), int64(p.m)
	upper, lower := y/(b*b), y%(b*b)
	var out []int
	for i, a := range [3]int64{lower % (b * v), lower / (b * v), upper} {
		size := p.r + 1
		if i == 1 {
			size--
		}
		for range size {
			out = append(out, int(a%m))
			a /= m
		}
		if a != 0 {
			panic("digit range")
		}
	}
	return out
}

// Verify the two competing estimates for any proposed smaller gap u.
func (p spacingPlan) verify() {
	m, n, w, v, b := p.m, p.n, p.w, p.v, p.b
	for u := 1; u < v; u++ {
		if n-u*b < (v-u)*(w-1) {
			panic("width inequality")
		}
		d := ((v - 1) / u) * u * b
		if 2*d < n || d > n-w+1 {
			panic("interval placement")
		}
		sq := func(x int) *big.Int { return ltimes(num(x), num(x)) }
		// Compare after multiplying the two bounds on 12 Var by N.
		lower := lplus(ltimes(num(12*(n-d)), sq(d)), ltimes(num(d), lminus(sq(d), num(1))))
		upper := ltimes(num(n), lplus(lminus(sq(n), num(1)), ltimes(num(v*v-1), lminus(sq(w), num(1)))))
		if lower.Cmp(upper) <= 0 {
			panic("second moment inequality")
		}
	}
	if m*w != n {
		panic("digit width")
	}
}

func (p spacingPlan) prices() (int64, int64) {
	n, w, v, m := int64(p.n), int64(p.w), int64(p.v), int64(p.m)
	return (2*(n-1) + v*(w-1)) / (m - 1), (2*(n*n-1) + v*v*(w*w-1)) / (m*m - 1)
}

func showSpacing() {
	fmt.Println("m,r,v,groups,b,first_digits,middle_digits,last_digits,price,coefficient_squares")
	for _, p := range spacingExamples() {
		p.verify()
		cost, norm := p.prices()
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", p.m, p.r, p.v, 3*p.r+2, p.b, p.r+1, p.r, p.r+1, cost, norm)
	}
}
