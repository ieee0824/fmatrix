package main

import (
	"math/rand/v2"
	"testing"
)

func TestApproxAll(t *testing.T) {
	rng := rand.New(rand.NewPCG(728561, 5518))
	for q := int64(3); q <= 8193; q += 2 {
		for _, n := range []int64{2, 3, 4, 6, 8, 12, 16, 24, 32, 64} {
			v := approxAt(q, n)
			p, b := v.p, v.b
			x := p * p * q * n * n
			if (b*n-1)*(b*n-1) > x || x > (b*n+1)*(b*n+1) || p > n || v.r > p || v.r < 1 {
				t.Fatal(q, n, v)
			}
			c := v.layout(q)
			for trial := range 12 {
				var z fiveTuple
				for j := range z {
					z[j] = rng.Int64N(q) - q/2
					if trial < 2 {
						z[j] = q / 2
						if c.rows[trial][j] < 0 {
							z[j] = -z[j]
						}
					}
				}
				checkFive(t, c, z)
			}
		}
	}
}
func TestApproxSmall(t *testing.T) {
	for q := int64(3); q <= 9; q += 2 {
		for _, n := range []int64{3, 7, 13, 21} {
			v := approxAt(q, n)
			c := v.layout(q)
			for i := int64(0); i < q*q*q*q*q; i++ {
				f := i
				var z fiveTuple
				for j := range z {
					z[j] = f%q - q/2
					f /= q
				}
				checkFive(t, c, z)
			}
		}
	}
}
