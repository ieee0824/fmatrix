package main

import (
	"math/rand/v2"
	"testing"
)

func TestNormsCoverage(t *testing.T) {
	cases := 0
	for k := 1; k <= 8192; k++ {
		for _, wider := range []bool{false, true} {
			v := normChoice(k, wider)
			n, q, r := v.parts, v.digit.q, v.base
			if r%2 != 0 || r > q || n > 3 || n*2731 < k {
				t.Fatal(v)
			}
			limit := v.limit(0, normRecoded)
			if n*limit > (r/2-1)*(r/2-1) {
				t.Fatal("sum constraint", v)
			}
			if n > 1 && n*(r*(((1<<24)-1)/q+2)+q/2+2) >= 1<<24 {
				t.Fatal("precision", v)
			}
			if n*3*(q/2+2)*(q/2+2) >= 1<<24 {
				t.Fatal("energy", v)
			}
			cases++
		}
	}
	t.Log("rules", cases)
}

func TestNormsCertificate(test *testing.T) {
	rng := rand.New(rand.NewPCG(603, 3))
	pass, reject := 0, 0
	for _, k := range []int{2731, 4096, 5376, 8192} {
		for _, wider := range []bool{false, true} {
			v := normChoice(k, wider)
			q, g, r := v.digit.q, v.digit.g, v.base
			for iter := range 15000 {
				var s, t, score, weight int
				var want [5]int
				good := true
				for range v.parts {
					bound := rng.IntN(q + 50)
					weight = max(weight, bound)
					var x [7]int
					for j := range 5 {
						n := bound
						if iter%2 == 0 {
							n = min(n, 60)
						}
						x[j] = rng.IntN(2*n+1) - n
						want[j] += x[j]
					}
					z := v.digit.encode(x)
					if max(oddAbs(z[0]), oddAbs(z[1])) >= 1<<24 {
						good = false
						break
					}
					low, _ := v.part(z[0], z[1], 0)
					for j := range 3 {
						score += low[j] * low[j]
					}
					s += z[0] + (r-q)*((z[0]-low[0])/q)
					t += z[1] + (r-q)*((z[1]-low[1])/q)
					if max(oddAbs(s), oddAbs(t)) >= 1<<24 {
						test.Fatal("combined word", v, s, t)
					}
				}
				if !good || score >= v.limit(weight, normRecoded) {
					reject++
					continue
				}
				x, u := centeredOdd(s, r), centeredOdd(t, r)
				a, b := (s-x)/r, (t-u)/r
				d := a - g*b
				w := centeredOdd(d, q)
				h := (d - w) / q
				got := [5]int{x, u, w, b + g*h, -h}
				if got != want {
					test.Fatal(v, score, weight, want, got)
				}
				pass++
			}
		}
	}
	if pass == 0 || reject == 0 {
		test.Fatal(pass, reject)
	}
	test.Log("accepted, declined", pass, reject)
}
