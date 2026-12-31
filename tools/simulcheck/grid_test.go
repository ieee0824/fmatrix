package main

import (
	"math/rand/v2"
	"testing"
)

// Count one scalar multiply-add for each nonzero on the left and
// each output column. There is no charge for decoding in this model.
func TestGridWork(t *testing.T) {
	for p := 1; p <= 6; p++ {
		for q := 1; p*q <= 6; q++ {
			n := 3 * p * q
			for mask := range 1 << (2 * p) {
				active, union := 0, 0
				for g := range 2 {
					seen := false
					for i := range p {
						if mask&(1<<(g*p+i)) != 0 {
							seen = true
							active++
						}
					}
					if seen {
						union++
					}
				}
				if union*(n/q) < active*(n/(p*q)) {
					t.Fatal(p, q, mask, active, union)
				}
			}
		}
	}
	// 2 identical active rows and 3 columns: one row of 3 beats
	// two rows of ceil(3/2). Divisibility is material.
	if rows, cols := 1*3, 2*((3+1)/2); rows >= cols {
		t.Fatal(rows, cols)
	}
}

// Check the p-by-q product identity with a shared inner dimension.
// Iterate every possible single term and then use longer independent
// ternary inputs. Keep the reference entirely in integers.
func TestGridDigits(t *testing.T) {
	g := rand.New(rand.NewPCG(569, 2))
	for _, d := range [][3]int{{1, 2, 31}, {2, 1, 31}, {1, 3, 31}, {3, 1, 31}, {2, 2, 37}, {2, 3, 8}, {3, 2, 8}} {
		p, q := d[0], d[1]
		for _, k := range []int{1, d[2]} {
			b := 2*k + 1
			stride, cases := 1, 257
			for range p {
				stride *= b
			}
			if k == 1 {
				cases = 1
				for range p + q {
					cases *= 3
				}
			}
			for no := range cases {
				code := no
				next := func() int {
					if k == 1 {
						v := code%3 - 1
						code /= 3
						return v
					}
					if no == 0 {
						return 1
					}
					return g.IntN(3) - 1
				}
				var expected [6]int
				var sum float32
				for range k {
					var a, x [3]int
					left, right := 0, 0
					for i := p - 1; i >= 0; i-- {
						a[i] = next()
						left = left*b + a[i]
					}
					for j := q - 1; j >= 0; j-- {
						x[j] = next()
						right = right*stride + x[j]
						for i := range p {
							expected[i+p*j] += a[i] * x[j]
						}
					}
					sum += float32(left) * float32(right)
				}
				v := int(sum)
				for i := range p * q {
					low := ((v+k)%b+b)%b - k
					if low != expected[i] {
						t.Fatal(d, k, no, i, low, expected[i])
					}
					v = (v - low) / b
				}
				if v != 0 {
					t.Fatal(d, k, no, v)
				}
			}
		}
	}
}
