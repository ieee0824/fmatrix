package main

import (
	"fmt"
	"math/big"
)

// Adjacent coefficients give (2m+1) columns in m dots. All matrices
// and interpolation weights below are exact. Only the last CSV column
// is displayed as a floating point approximation.
type slopePlan struct {
	m                       int
	width, z, j, p, q, a, b *big.Int
	d, h                    [][]*big.Int
	margin                  *big.Int
}

func slopeFraction(x, y *big.Int) *big.Rat { return new(big.Rat).SetFrac(x, y) }
func slopePower(x *big.Rat, n int) *big.Rat {
	return slopeFraction(power(x.Num(), n), power(x.Denom(), n))
}
func slopeAdd(x, y *big.Rat) *big.Rat { return new(big.Rat).Add(x, y) }
func slopeSub(x, y *big.Rat) *big.Rat { return new(big.Rat).Sub(x, y) }
func slopeMul(x, y *big.Rat) *big.Rat { return new(big.Rat).Mul(x, y) }
func slopeDiv(x, y *big.Rat) *big.Rat { return new(big.Rat).Quo(x, y) }

func makeSlope(width *big.Int, m int) *slopePlan {
	if m < 3 || m > 8 || width.Bit(0) != 1 || width.BitLen() > 500 || width.Cmp(power(num(16), m)) < 0 {
		panic("slope sample sizes")
	}
	z := num(4)
	target := power(width, m-2)
	for power(z, 3*m).Cmp(target) < 0 {
		z.Lsh(z, 1)
	}
	pad := ltimes(num(m), lplus(z, num(1)))
	bigQ := lplus(width, pad)
	j := root(bigQ, m)
	if power(j, m).Cmp(bigQ) > 0 {
		j.Sub(j, num(1))
	}
	j.Add(j, num(2))
	if j.Bit(0) == 0 {
		j.Add(j, num(1))
	}
	// Largest p with (j-z/p)^m <= bigQ, by integer bisection.
	p, q := num(0), new(big.Int).Set(z)
	for lminus(q, p).Cmp(num(1)) > 0 {
		r := new(big.Int).Rsh(lplus(p, q), 1)
		if power(lminus(ltimes(j, r), z), m).Cmp(ltimes(bigQ, power(r, m))) <= 0 || ltimes(j, r).Cmp(z) < 0 {
			p = r
		} else {
			q = r
		}
	}
	a, b := lminus(ltimes(j, p), z), lminus(ltimes(j, q), z)
	if p.Sign() <= 0 || a.Sign() <= 0 || new(big.Int).GCD(nil, nil, a, b).Cmp(num(1)) != 0 {
		panic("invalid slopes")
	}
	s, t := slopeFraction(a, p), slopeFraction(b, q)
	sm, tm := slopePower(s, m), slopePower(t, m)
	x := lreal(bigQ)
	if sm.Cmp(x) > 0 || tm.Cmp(x) < 0 || s.Cmp(t) >= 0 {
		panic("interpolation bounds")
	}
	weight := slopeDiv(slopeSub(x, sm), slopeSub(tm, sm))
	left, right := slopeMul(sm, s), slopeMul(tm, t)
	f := slopeAdd(left, slopeMul(weight, slopeSub(right, left)))
	above := slopeSub(x, slopeDiv(f, t))
	below := slopeSub(x, slopeDiv(f, s))
	if above.Sign() < 0 || below.Sign() > 0 {
		panic("wrong signs")
	}

	// Row i of D0 is c_i times a binomial vector v with v.n = 1.
	// Solve D0-D* = S B by the bidiagonal recurrence and round S once.
	d, w := make([][]*big.Int, m+1), make([][]*big.Int, m+1)
	var margin *big.Int
	for i := range m + 1 {
		c := ltimes(power(a, i), power(b, m-i))
		d[i], w[i] = lzeros(m+1), lzeros(m)
		prev := new(big.Rat)
		gap := num(0)
		for k := range m + 1 {
			value := ltimes(c, new(big.Int).Binomial(int64(m), int64(k)))
			if k%2 != 0 {
				value.Neg(value)
			}
			real := x
			if k > i {
				real = slopeMul(above, slopeFraction(power(b, k-i), power(a, k-i)))
			}
			if k < i {
				real = slopeMul(below, slopeFraction(power(a, i-k), power(b, i-k)))
			}
			diff := slopeAdd(slopeSub(lreal(value), real), slopeMul(lreal(q), prev))
			if k > 0 {
				value.Add(value, ltimes(q, w[i][k-1]))
			}
			if k < m {
				prev = slopeDiv(diff, lreal(p))
				w[i][k] = lround(prev)
				value.Sub(value, ltimes(p, w[i][k]))
			} else if diff.Sign() != 0 {
				panic("interpolation identity")
			}
			d[i][k] = value
			if i == k {
				gap.Add(gap, value)
			} else {
				gap.Sub(gap, new(big.Int).Abs(value))
			}
		}
		if margin == nil || gap.Cmp(margin) < 0 {
			margin = gap
		}
	}
	if ltimes(margin, num(2)).Cmp(width) < 0 {
		panic("sample outside diagonal guarantee")
	}
	h := make([][]*big.Int, m)
	for i := range m {
		h[i] = lzeros(m)
		for k := range m {
			h[i][k] = lminus(ltimes(b, w[i+1][k]), ltimes(a, w[i][k]))
		}
	}
	return &slopePlan{m, width, z, j, p, q, a, b, d, h, margin}
}

func (s *slopePlan) price() *big.Int {
	p := num(0)
	for _, row := range s.h {
		x := lplus(s.a, s.b)
		for _, v := range row {
			x.Add(x, new(big.Int).Abs(v))
		}
		if x.Cmp(p) > 0 {
			p = x
		}
	}
	return p
}
func (s *slopePlan) encode(x []*big.Int) []*big.Int {
	z := lzeros(s.m)
	for i := range z {
		z[i] = lplus(lminus(ltimes(s.a, x[i]), ltimes(s.b, x[i+1])), ldot(s.h[i], x[s.m+1:]))
	}
	return z
}

// Exact Gaussian elimination. The strict dominance of D implies
// that each leading principal submatrix is nonsingular.
func slopeSolve(d [][]*big.Int, y []*big.Int) []*big.Rat {
	n := len(y)
	a := make([][]*big.Rat, n)
	for i := range n {
		a[i] = make([]*big.Rat, n+1)
		for j := range n {
			a[i][j] = lreal(d[i][j])
		}
		a[i][n] = lreal(y[i])
	}
	for j := range n {
		for i := j + 1; i < n; i++ {
			f := slopeDiv(a[i][j], a[j][j])
			for k := j + 1; k <= n; k++ {
				a[i][k] = slopeSub(a[i][k], slopeMul(f, a[j][k]))
			}
		}
	}
	out := make([]*big.Rat, n)
	for i := n - 1; i >= 0; i-- {
		f := a[i][n]
		for j := i + 1; j < n; j++ {
			f = slopeSub(f, slopeMul(a[i][j], out[j]))
		}
		out[i] = slopeDiv(f, a[i][i])
	}
	return out
}

func (s *slopePlan) decode(z []*big.Int) ([]*big.Int, int) {
	m := s.m
	// Find any particular integer solution of U x* = z.
	value := num(0)
	for i, a := range z {
		value.Add(value, ltimes(a, ltimes(power(s.a, m-1-i), power(s.b, i))))
	}
	mod := power(s.b, m)
	inv := new(big.Int).ModInverse(power(s.a, m), mod)
	x := lzeros(m + 1)
	x[0].Mod(ltimes(value, inv), mod)
	for i, v := range z {
		x[i+1] = lquo(lminus(ltimes(s.a, x[i]), v), s.b)
	}
	// D^-1 x* is less than one unit from the required corrections.
	actual := slopeSolve(s.d, x)
	near, far := lzeros(m+1), lzeros(m+1)
	for i, r := range actual {
		near[i] = lround(r)
		far[i] = lminus(lplus(lfloor(r), lceil(r)), near[i])
	}
	w, out := lzeros(m+1), lzeros(2*m+1)
	for mask := 0; mask < 1<<(m+1); mask++ {
		for j := range w {
			w[j] = near[j]
			if mask&(1<<j) != 0 {
				w[j] = far[j]
			}
		}
		good := true
		for i, row := range s.d {
			out[i] = lminus(x[i], ldot(row, w))
			if new(big.Int).Lsh(new(big.Int).Abs(out[i]), 1).Cmp(s.width) >= 0 {
				good = false
				break
			}
		}
		if good {
			for i := range m {
				out[m+1+i] = lminus(ltimes(s.p, w[i]), ltimes(s.q, w[i+1]))
			}
			return out, mask + 1
		}
	}
	panic("invalid mixed product")
}

var slopeGrid = []int{5, 8, 12, 18, 24, 36}

func slopeSample(m, e int) *slopePlan {
	return makeSlope(lplus(new(big.Int).Lsh(num(3), uint(m*e-1)), num(1)), m)
}

func showSlope() {
	fmt.Println("observations,columns,e,width_bits,z,p,low_a,low_b,diagonal_margin,price,normalized_excess")
	for m := 3; m <= 8; m++ {
		for _, e := range slopeGrid {
			s := slopeSample(m, e)
			cost := s.price()
			// Display the excess over the leading term, using a 96
			// fractional-bit upper root only for the printed ratio.
			loss := slopeSub(lreal(cost), lroot(s.width, m+1, m))
			ratio, _ := slopeDiv(loss, lroot(s.width, m+1, 3*m)).Float64()
			fmt.Printf("%d,%d,%d,%d,%s,%s,%s,%s,%s,%s,%.9g\n", m, 2*m+1, e, s.width.BitLen(), s.z, s.p, s.a, s.b, s.margin, cost, ratio)
		}
	}
}
