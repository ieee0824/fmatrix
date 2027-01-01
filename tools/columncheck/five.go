package main

import (
	"fmt"
	"math"
)

// Bounded reference for the three 5-to-2 layouts. Entries are in
// x,y,u,v,w order, independently of the description of each decoder.
// This small study uses int64 even when targeting a 32-bit machine.
type fiveTuple [5]int64
type fiveMap struct {
	rows   [2]fiveTuple
	decode func(z, s int64) fiveTuple
}

func mag5(x int64) int64 { return max(x, -x) }
func nearest5(x, n int64) int64 {
	if x < 0 {
		return -nearest5(-x, n)
	}
	return (x + n/2) / n
}
func center5(x, n int64) int64 { return x - n*nearest5(x, n) }
func (c fiveMap) cost() int64 {
	var high int64
	for _, row := range c.rows {
		var sum int64
		for _, v := range row {
			sum += mag5(v)
		}
		high = max(high, sum)
	}
	return high
}
func (c fiveMap) encode(x fiveTuple) (int64, int64) {
	var r, s int64
	for i, v := range x {
		r += v * c.rows[0][i]
		s += v * c.rows[1][i]
	}
	return r, s
}

func checkWidth5(q int64) {
	if q < 3 || q > 8193 {
		panic("five study width")
	}
}

// Let Z0 - g Z1 cancel the shared w digit and all high digits
// modulo g^2. The cross coefficient e avoids rounding q up to a
// multiple of g. A padded width of 1024 uses e=0.
func cross5(q int64) fiveMap {
	checkWidth5(q)
	g := int64(math.Ceil(math.Sqrt(float64(q))))
	e := center5(q, g)
	return fiveMap{[2]fiveTuple{{1, g * q, 0, 0, g}, {0, e, g, g * q, 1}}, func(z, s int64) fiveTuple {
		x := center5(z-g*s, g*g)
		first := (z - x) / g
		w := center5(first, q)
		y := (first - w) / q
		second := (s - w - e*y) / g
		u := center5(second, q)
		return fiveTuple{x, y, u, (second - u) / q, w}
	}}
}

func shear5(q int64) fiveMap {
	checkWidth5(q)
	r := int64(math.Sqrt(float64(q)))
	h := q - r*r
	a := r * (q + h)
	var best fiveMap
	for _, d := range []int64{h * h / (r + 1), (h*h + r) / (r + 1)} {
		l := r*h + d
		c := fiveMap{[2]fiveTuple{{r, a + d, -1, -h, 0}, {h, h*h - r*d, r, a, 1}}, func(z, s int64) fiveTuple {
			w := center5(r*z+s, q)
			R := (r*z + s - w) / q
			S := r*R - z
			// q*R - r*S differs from det*y by less than det,
			// so floor and ceiling bracket the true y.
			det := q*q + r*l
			f := q*R - r*S
			lo := (f - (f%det+det)%det) / det
			for y := lo; y <= lo+1; y++ {
				u := center5(S+l*y, q)
				v := (S + l*y - u) / q
				x := R - q*y - r*v
				if 2*max(mag5(x), mag5(y), mag5(u), mag5(v), mag5(w)) < q {
					return fiveTuple{x, y, u, v, w}
				}
			}
			panic("invalid shear observation")
		}}
		if best.decode == nil || c.cost() < best.cost() {
			best = c
		}
	}
	return best
}

// Inverses of the small coprime spacings used to read individual
// digits. Composite and non-prime-power widths are routine here.
func inv5(x, n int64) int64 {
	if n == 1 {
		return 0
	}
	a, b := n, (x%n+n)%n
	u, v := int64(0), int64(1)
	for b > 0 {
		d := a / b
		a, b = b, a-d*b
		u, v = v, u-d*v
	}
	if a != 1 {
		panic("non-coprime spacing")
	}
	return u
}

type projection5 struct{ p, a, b, m, x, y, l, c, d, t int64 }

func (e projection5) layout(q int64) fiveMap {
	checkWidth5(q)
	p, a, b, m, X, Y, l, C, D, t := e.p, e.a, e.b, e.m, e.x, e.y, e.l, e.c, e.d, e.t
	j := b + a*t
	if b*X+a*Y != m*q || b*C+a*D != q*q || l < q || a < 1 || b < 1 {
		panic("invalid 5-to-2 projection")
	}
	iw, ix := inv5(j, q), inv5(m, q)
	return fiveMap{[2]fiveTuple{{X, a*l + p*C, -a, C, 1}, {Y, p*D - b*l, b, D, t}}, func(z, s int64) fiveTuple {
		f := b*z + a*s
		w := center5((f%q)*iw, q)
		f = (f - j*w) / q
		x := center5((f%q)*ix, q)
		h := (f - m*x) / q
		r := (s - Y*x - t*w - D*h) / b
		u := center5(r, l)
		y := (u - r) / l
		return fiveTuple{x, y, u, h - p*y, w}
	}}
}

// Explicit construction for odd q. Search is unnecessary here.
func uniform5(q int64) projection5 {
	checkWidth5(q)
	f := math.Sqrt(float64(q))
	a := 2*int64(f/2) + 1
	n := int64(math.Ceil(math.Sqrt(f)))
	delta := f - float64(a)
	j, p := int64(1), n
	if math.Abs(delta)*float64(n) > 1 {
		for float64(j) < math.Abs(delta)*float64(n) {
			j *= 2
		}
		p = int64(math.Round(float64(j) / math.Abs(delta)))
	}
	if delta < 0 {
		j = -j
	}
	b := p*a + j
	X := center5(q*inv5(b, a), a)
	Y := (q - b*X) / a
	bottom := (b*q + p - 1) / p
	d := bottom + ((inv5(a, b)*q*q-bottom)%b+b)%b
	return projection5{p, a, b, 1, X, Y, nearest5(p*d, b), (q*q - a*d) / b, d, -p}
}

// Bounded search for smaller finite costs. No claim of optimality.
// It is fully specified by integer offsets from the displayed roots.
func search5(q int64) projection5 {
	checkWidth5(q)
	f := math.Sqrt(float64(q))
	limit := 3 * int64(math.Ceil(math.Sqrt(f)))
	best := uniform5(q)
	cost := best.layout(q).cost()
	for p := int64(1); p <= limit; p++ {
		b0 := int64(math.Round(float64(p) * f))
		for a := max(1, int64(f)-2); a <= int64(f)+3; a++ {
			for b := max(1, b0-3); b <= b0+3; b++ {
				if gcd(int(a), int(b)) != 1 || gcd(int(b), int(q)) != 1 {
					continue
				}
				i := inv5(b, a)
				c0 := center5(q*q*i, a)
				d0 := (q*q - b*c0) / a
				// Floor of (b*q/p - d0)/b, including negative values.
				den, num := p*b, b*q-p*d0
				t0 := (num - (num%den+den)%den) / den
				for t := t0; t <= t0+4; t++ {
					C, D := c0-a*t, d0+b*t
					if mag5(D)+b >= cost {
						continue
					}
					l0 := max(q, nearest5(p*D, b))
					for l := max(q, l0-1); l <= l0+1; l++ {
						v0, v1 := a+mag5(C)+mag5(a*l+p*C)+1, b+mag5(D)+mag5(p*D-b*l)
						if max(v0, v1) >= cost {
							continue
						}
						for m := int64(1); m <= 8; m++ {
							if gcd(int(m), int(q)) != 1 {
								continue
							}
							x0 := center5(m*q*i, a)
							for step := int64(0); step <= 6; step++ {
								X := x0 + step*a
								Y := (m*q - b*X) / a
								v := max(v0+mag5(X), v1+mag5(Y))
								if v < cost {
									best = projection5{p, a, b, m, X, Y, l, C, D, 0}
									cost = v
								}
							}
						}
					}
				}
			}
		}
	}
	return best
}

func showFive() {
	fmt.Println("k,lower,shared,high,cross,shear,uniform,projection,best,p,a,b,m,X,Y,L,C,D,t")
	for _, k := range append([]int{511}, lengths...) {
		q := int64(2*k + 1)
		baseline := design(k, 5, 2)
		h := newChain(k, 2, 1).high()
		e := search5(q)
		v := e.layout(q).cost()
		c, s := cross5(q).cost(), shear5(q).cost()
		u := uniform5(q).layout(q).cost()
		best := min(c, s, v, baseline.cost().Int64(), h.cost().Int64())
		fmt.Printf("%d,%s,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", k, baseline.lower(), baseline.cost(), h.cost(), c, s, u, v, best, e.p, e.a, e.b, e.m, e.x, e.y, e.l, e.c, e.d, e.t)
	}
}
