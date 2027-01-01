package main

import "fmt"

// The rows in fiveMap follow the x,y,u,v,w convention. In the proof
// the three linked digits are (x,u,w) and the two high digits (y,v).
type stairPlan struct {
	q, j int64
	h    [2][2]int64
	d    [3][3]int64
}

// With this finite sample limit even the squared upper bound and
// the intermediate terms of the decoder below fit in int64.
const stairLimit = 131071

func stairConfig(q int64) stairPlan {
	if q < 3 || q > stairLimit || q%2 != 1 {
		panic("stairs sample width")
	}
	j := int64(1)
	for (j+1)*(j+1) <= q {
		j++
	}
	n := q - j*j
	c, d := (n+1)/2, j-n/2
	b, e := d, c
	if 2*d > j {
		b++
	}
	if 2*c > j+1 {
		e--
	}
	a, f := 2*j+1-n-b, n-e
	return stairPlan{q: q, j: j,
		h: [2][2]int64{{j*q + (j+1)*c, (j+1)*d - j*b}, {(j+1)*e - j*c, (j+1)*q - j*d}},
		d: [3][3]int64{{q, a, b}, {-c, q, d}, {-e, -f, q}},
	}
}

// Solve the low digits once. A change in either rounded high digit
// translates this solution by a column of D. Since q+b <= (j+1)^2,
// a single addition or subtraction of the common period suffices.
func (p stairPlan) recover(z, s int64) (fiveTuple, int) {
	j, k := p.j, p.q/2
	r, t := p.h[0], p.h[1]
	y0, v0 := nearest5(z, r[0]), nearest5(s, t[1])
	a, b := z-r[0]*y0-r[1]*v0, s-t[0]*y0-t[1]*v0
	period := (j + 1) * (j + 1)
	x0 := center5((j+1)*(b-a)-a, period)
	u0 := x0 - (a+x0)/(j+1)
	w0 := u0 - (b+u0)/(j+1)
	if max(mag5(x0), mag5(u0), mag5(w0)) <= k {
		return fiveTuple{x0, y0, u0, v0, w0}, 1
	}
	attempts := 1
	for _, dy := range [3]int64{0, -1, 1} {
		for _, dv := range [3]int64{0, -1, 1} {
			if dy == 0 && dv == 0 {
				continue
			}
			attempts++
			x := x0 - p.d[0][0]*dy + p.d[0][2]*dv
			u := u0 - p.d[1][0]*dy + p.d[1][2]*dv
			w := w0 - p.d[2][0]*dy + p.d[2][2]*dv
			if x > k {
				x -= period
				u -= j * (j + 1)
				w -= j * j
			} else if x < -k {
				x += period
				u += j * (j + 1)
				w += j * j
			}
			if max(mag5(x), mag5(u), mag5(w)) <= k {
				return fiveTuple{x, y0 + dy, u, v0 + dv, w}, attempts
			}
		}
	}
	panic("outside the stairs image")
}
func (p stairPlan) layout() fiveMap {
	j, r, t := p.j, p.h[0], p.h[1]
	return fiveMap{[2]fiveTuple{{j, r[0], -j - 1, r[1], 0}, {0, t[0], j, t[1], -j - 1}}, func(z, s int64) fiveTuple {
		x, _ := p.recover(z, s)
		return x
	}}
}

// Aggregate over the same widths used for the earlier constructions.
// Keep the old coefficient counts. The decoder operation counts differ.
func showStairs() {
	fmt.Println("k,q,counting,peel,cross,shear,uniform,projection,steps,steps_minus_counting,h00,h01,h10,h11")
	for _, k := range []int{1, 2, 3, 4, 5, 7, 9, 15, 31, 63, 127, 255, 331, 384, 511, 512, 640, 768, 1024, 1152, 1536, 2048, 2560, 2895, 3003, 4005, 4095, 4096} {
		q := int64(2*k + 1)
		p := stairConfig(q)
		c := p.layout().cost()
		pl := plan{k: k, q: num(int(q)), n: 5, m: 2}
		lo := pl.lower().Int64()
		lower := maxFromSum(peel(k, 5, 2).combined, 2).Int64()
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", k, q, lo, lower,
			cross5(q).cost(), shear5(q).cost(), uniform5(q).layout(q).cost(), search5(q).layout(q).cost(),
			c, c-lo, p.h[0][0], p.h[0][1], p.h[1][0], p.h[1][1])
	}
}
