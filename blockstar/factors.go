package blockstar

import (
	"math"
	"math/big"
	"slices"
)

// Chain describes T = F_k ... F_1. Factor i (zero-based) has
// Widths[i+1] rows and Widths[i] columns in row-major order.
type Chain struct {
	Widths  []int
	Factors [][]int64
}

// SplitRows returns an integer rank factorization of a nonzero pattern.
// It uses unimodular row operations and tracks the inverse operations
// on a second matrix. Exact compilation may use large integers. If the
// rank is zero or full, or coefficients do not fit int64, return one dense stage.
// The second result is the ordinary rank over the rationals.
func SplitRows(a []int64, h, w int) (Chain, int, error) {
	if h < 1 || w < 1 || len(a)/h != w || len(a)%h != 0 || h > math.MaxInt/h {
		return Chain{}, 0, ErrShape
	}
	direct := func(rank int) (Chain, int, error) {
		return Chain{[]int{w, h}, [][]int64{slices.Clone(a)}}, rank, nil
	}
	b := make([]big.Int, len(a))
	for i, v := range a {
		b[i].SetInt64(v)
	}
	l := make([]big.Int, h*h)
	for i := range h {
		l[i*h+i].SetInt64(1)
	}
	r := 0
	var g, x, y, u, v, s, t, p, q big.Int
	for j := 0; j < w && r < h; j++ {
		for i := r + 1; i < h; i++ {
			m, n := &b[r*w+j], &b[i*w+j]
			if n.Sign() == 0 {
				continue
			}
			// [[x,y],[-v,u]] sends (m,n) to (g,0).
			g.GCD(&x, &y, m, n)
			u.Quo(m, &g)
			v.Quo(n, &g)
			for k := j; k < w; k++ {
				m, n := &b[r*w+k], &b[i*w+k]
				s.Add(p.Mul(&x, m), q.Mul(&y, n))
				t.Sub(p.Mul(&u, n), q.Mul(&v, m))
				m.Set(&s)
				n.Set(&t)
			}
			for k := range h {
				m, n := &l[k*h+r], &l[k*h+i]
				s.Add(p.Mul(&u, m), q.Mul(&v, n))
				t.Sub(p.Mul(&x, n), q.Mul(&y, m))
				m.Set(&s)
				n.Set(&t)
			}
		}
		if b[r*w+j].Sign() != 0 {
			r++
		}
	}
	if r == 0 || r == min(h, w) {
		return direct(r)
	}
	right, left := make([]int64, r*w), make([]int64, h*r)
	for i := range right {
		if !b[i].IsInt64() {
			return direct(r)
		}
		right[i] = b[i].Int64()
	}
	for i := range h {
		for j := range r {
			val := &l[i*h+j]
			if !val.IsInt64() {
				return direct(r)
			}
			left[i*r+j] = val.Int64()
		}
	}
	return Chain{[]int{w, r, h}, [][]int64{right, left}}, r, nil
}

// Verify each final column over Z, including cancellation through
// intermediate entries that exceed a machine word.
func (c Chain) check(a []int64) bool {
	d := c.Widths
	if len(d) < 2 || len(c.Factors) != len(d)-1 {
		return false
	}
	size := d[0]
	for i, x := range c.Factors {
		if d[i] <= 0 || d[i+1] <= 0 || d[i] > math.MaxInt/d[i+1] || len(x) != d[i]*d[i+1] {
			return false
		}
		size = max(size, d[i+1])
	}
	if len(a)/d[0] != d[len(d)-1] || len(a)%d[0] != 0 {
		return false
	}
	if len(c.Factors) == 1 {
		return slices.Equal(c.Factors[0], a)
	}
	u, v := make([]big.Int, size), make([]big.Int, size)
	var prod, m big.Int
	for j := range d[0] {
		for i := range d[1] {
			u[i].SetInt64(c.Factors[0][i*d[0]+j])
		}
		for f := 1; f < len(c.Factors); f++ {
			for i := range d[f+1] {
				v[i].SetInt64(0)
				for k, t := range c.Factors[f][i*d[f] : (i+1)*d[f]] {
					if t != 0 {
						m.SetInt64(t)
						v[i].Add(&v[i], prod.Mul(&m, &u[k]))
					}
				}
			}
			u, v = v, u
		}
		for i := range d[len(d)-1] {
			if !u[i].IsInt64() || u[i].Int64() != a[i*d[0]+j] {
				return false
			}
		}
	}
	return true
}
