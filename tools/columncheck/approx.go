package main

import (
	"fmt"
	"math"
)

// Consecutive fractions b/p and a/r with br-ap=1. The final
// projection reads a mixture p*y + r*v rather than p*y + v.
// All maps in this bounded experiment fit comfortably in int64.
type nearPair struct{ p, r, a, b, x, y, A, B, C, D, l int64 }

func approximate(q, p, b int64) nearPair {
	checkWidth5(q)
	if q%2 == 0 || p < 1 || p > 64 || b < 2 || b > 6000 || gcd(int(b), int(p)) != 1 {
		panic("approximation range")
	}
	r := inv5(b, p)
	if r <= 0 {
		r += p
	}
	a := (b*r - 1) / p
	if a < 1 || b*r-a*p != 1 {
		panic("neighbor")
	}
	// bX+aY=q, with |X| <= a/2.
	X := center5(r*q, a)
	Y := (q - b*X) / a
	// a^{-1} = -p (mod b). Shift B into (-b,0] and D into
	// [bq/p,bq/p+b). This guarantees pD-rB>=bq.
	B := -(p * p * q * q % b)
	A := (p*q*q - a*B) / b
	low := (b*q + p - 1) / p
	D := low + ((-p*r*q*q-low)%b+b)%b
	C := (r*q*q - a*D) / b
	l := (p*D - r*B) / b
	return nearPair{p, r, a, b, X, Y, A, B, C, D, l}
}

func (v nearPair) layout(q int64) fiveMap {
	p, r, a, b, X, Y, A, B, C, D, l := v.p, v.r, v.a, v.b, v.x, v.y, v.A, v.B, v.C, v.D, v.l
	if b*r-a*p != 1 || b*X+a*Y != q || b*A+a*B != p*q*q || b*C+a*D != r*q*q ||
		l < q || p*D-r*B != b*l || p*C-r*A != -a*l {
		panic("projection identity")
	}
	inv := inv5(p, r)
	return fiveMap{[2]fiveTuple{{X, A, -a, C, r}, {Y, B, b, D, -p}}, func(z, s int64) fiveTuple {
		f := b*z + a*s
		w := center5(f, q)
		f = (f - w) / q
		x := center5(f, q)
		mix := (f - x) / q
		y0 := center5((mix%r)*inv, r)
		v0 := (mix - p*y0) / r
		value := (s - Y*x + p*w - B*y0 - D*v0) / b
		u := center5(value, l)
		k := (value - u) / l
		return fiveTuple{x, y0 - r*k, u, v0 + p*k, w}
	}}
}

// Compute one valid Dirichlet approximation directly. All comparisons
// with 1/N use integers: (bN-1)^2 <= p^2*q*N^2 <= (bN+1)^2.
func approxAt(q, N int64) nearPair {
	checkWidth5(q)
	if N < 1 || N > 64 {
		panic("denominator range")
	}
	for p := int64(1); p <= N; p++ {
		b := int64(math.Round(float64(p) * math.Sqrt(float64(q))))
		x := p * p * q * N * N
		if (b*N-1)*(b*N-1) <= x && x <= (b*N+1)*(b*N+1) {
			d := int64(gcd(int(p), int(b)))
			return approximate(q, p/d, b/d)
		}
	}
	panic("approximation not found")
}

func approxLimits(x int64) (t, cap int64) {
	t = 1
	for t*t*t*t*t*t < x {
		t++
	}
	cap = 1
	for cap*cap*cap*cap < x {
		cap++
	}
	return
}

// Use a dyadic set of denominator limits and include the uniform
// construction once. All costs include the five column coefficients.
func averageBlock(lo, hi int64) (int, int, int, int64, int64, int64) {
	t, cap := approxLimits(lo)
	count, rare, improved := 0, 0, 0
	var total, minimal, after int64
	for q := lo | 1; q < hi; q += 2 {
		count++
		old := uniform5(q).layout(q).cost()
		best := old
		seen := false
		for N := t; N <= cap; N *= 2 {
			v := approxAt(q, N)
			if v.p >= t {
				seen = true
			}
			best = min(best, v.layout(q).cost())
		}
		if !seen {
			rare++
		}
		if best < old {
			improved++
		}
		lower := plan{k: int(q / 2), n: 5, m: 2, q: num(int(q))}
		minimal += lower.lower().Int64()
		total += old
		after += best
	}
	return count, rare, improved, minimal, total - minimal, after - minimal
}

func showApprox() {
	fmt.Println("width_from,width_to_exclusive,odd_widths,short_denominator_only,improved,lower_total,uniform_excess,best_excess")
	for x := int64(8); x <= 4096; x *= 2 {
		n, r, i, l, a, b := averageBlock(x, 2*x)
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d\n", x, 2*x, n, r, i, l, a, b)
	}
}
