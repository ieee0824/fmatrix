package blockquant

import (
	"math"
	"math/bits"
)

// For a positive scale s, divide the reduction in squared error by s.
// Every possible increment of one digit contributes the positive part
// of 2*x-(2*d+1)*s. This is convex in s, so the chord through the two
// endpoints is an upper bound over the entire interval.
type point struct {
	s, h  float64
	q     int    // squared norm of the integer assignment
	first [7]int // start of each active suffix of sorted magnitudes
}

type search struct {
	x     []float32
	sums  []float64
	gain  float64
	scale float32
	slack float64
	left  int
}

// For fixed digits, project onto the nearest FP32 scale. Even when it
// falls outside the current interval, this assignment is feasible. At
// that scale nearest-digit reassignment can only increase the gain.
func (c *search) consider(p float64, q int) {
	if q == 0 {
		return
	}
	a := float64(float32(min(p/float64(q), math.MaxFloat32)))
	if g := a * (2*p - a*float64(q)); g > c.gain || g == c.gain && a > float64(c.scale) {
		c.gain, c.scale = g, float32(a)
	}
}

func (c *search) eval(s float64, a, b *point) point {
	v := point{s: s}
	var p float64
	for d := range 7 {
		odd := 2*d + 1
		cut := s * (0.5 * float64(odd))
		i, j := a.first[d], b.first[d]
		for i < j {
			m := (i + j) / 2
			if float64(c.x[m]) <= cut {
				i = m + 1
			} else {
				j = m
			}
		}
		v.first[d] = i
		p += c.sums[i]
		v.q += odd * (len(c.x) - i)
	}
	v.h = 2*p - s*float64(v.q)
	c.consider(p, v.q)
	return v
}

// Let h(u) interpolate h(a),h(b), and u=a+(b-a)*t. Then u*h(u)
// equals a*h(a)+B*t-A*t^2. The endpoint values and its stationary
// point, when interior, suffice to bound every possible gain.
func chordUpper(a, b *point) float64 {
	d := b.s - a.s
	h := a.h - b.h
	A := d * h
	B := d*a.h - a.s*h
	if B <= 0 {
		return a.s * a.h
	}
	if B >= 2*A {
		return b.s * b.h
	}
	return a.s*a.h + B*B/(4*A)
}

func (c *search) visit(a, b *point) {
	// The integer vector at either endpoint has already been examined.
	// With q difference <= 1 there cannot be an intermediate assignment.
	if a.q-b.q <= 1 || c.left <= 0 || chordUpper(a, b)+c.slack < c.gain {
		return
	}
	s := float64(float32(0.5 * (a.s + b.s)))
	if s <= a.s || s >= b.s {
		return
	}
	c.left--
	v := c.eval(s, a, b)
	c.visit(a, &v)
	c.visit(&v, b)
}

// x is sorted and positive. sums has room for len(x)+1 entries.
// The search is bounded even for pathological inputs: an excessive
// number of subdivisions triggers the linear seven-way sweep.
func chord(x []float32, sums []float64) float32 {
	n := len(x)
	sums = sums[:n+1]
	sums[n] = 0
	for i := n - 1; i >= 0; i-- {
		sums[i] = sums[i+1] + float64(x[i])
	}
	peak := float64(x[n-1])
	// Cap evaluations at O(n/log(n+1)). Together with the linear
	// fallback this bounds the work after sorting by O(n).
	c := search{x: x, sums: sums, left: max(32, (4*n)/bits.Len(uint(n)))}
	// Floating point comparisons near the bound should visit more
	// nodes. The bound itself is a real-arithmetic identity.
	c.slack = 256 * float64(n+1) / (1 << 53) * peak * sums[0]
	a := point{h: 14 * sums[0], q: 49 * n}
	c.consider(7*sums[0], a.q)
	b := point{s: 2 * peak}
	for d := range b.first {
		b.first[d] = n
	}
	if b.s > math.MaxFloat32 {
		b = c.eval(math.MaxFloat32, &a, &b)
	}
	mid := float64(float32(peak / 7))
	if mid > 0 {
		v := c.eval(mid, &a, &b)
		c.visit(&a, &v)
		c.visit(&v, &b)
	} else {
		c.visit(&a, &b)
	}
	if c.left <= 0 {
		return sweep(x)
	}
	return c.scale
}
