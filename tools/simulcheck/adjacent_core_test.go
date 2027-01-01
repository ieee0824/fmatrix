package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Compare exact integer division, fused operations and separately
// rounded multiplication. All must reproduce the three observations.
func TestAdjacentPolynomial(t *testing.T) {
	rng := rand.New(rand.NewPCG(1538, 211))
	const cap = 1<<24 - 1
	const bias = float32(1.5 * (1 << 23))
	for _, v := range []adjacentRule{adjacentChoice(512, false), adjacentChoice(768, false), adjacentChoice(1024, false), adjacentChoice(1152, false), adjacentChoice(1152, true)} {
		if !v.valid() {
			t.Fatal(v)
		}
		for trial := range 100000 {
			var z [3]int
			for i := range z {
				z[i] = rng.IntN(2*cap+1) - cap
				if trial < 8 {
					z[i] = cap * (1 - 2*(trial>>i&1))
				}
			}
			u, w := v.decode(z)
			for _, fused := range []bool{false, true} {
				mul := func(x, y, z float32) float32 {
					if fused {
						return float32(math.FMA(float64(x), float64(y), float64(z)))
					}
					return float32(x*y) + z
				}
				a, b := v.a, v.b
				h := float32(z[0]) * (1 / float32(b*b*b))
				h = mul(float32(z[1]), -1/float32(b*b), h)
				h = mul(float32(z[2]), 1/float32(b), h)
				var p [4]float32
				p[3] = h + bias - bias
				for i := 2; i >= 0; i-- {
					p[i] = mul(-float32(b), p[i+1], float32(z[i]))
				}
				for i, r := range p {
					y := mul(r, 1/float32(a), bias) - bias
					x := mul(-float32(a), y, r)
					if int(x)+a*int(y) != int(r) || oddAbs(int(x)) > a/2+2 || oddAbs(int(r)) >= 1<<24 {
						t.Fatal(v, z, i, x, y, r)
					}
					if i < 3 && (int(r)+b*int(p[i+1]) != z[i] || u[i]+a*w[i]+b*(u[i+1]+a*w[i+1]) != z[i]) {
						t.Fatal(v, z, p, u, w)
					}
				}
			}
		}
	}
}

// Enumerate all eight low and high outputs over a tiny range and
// verify that no accepted tuple can be an alternative representation.
func TestAdjacentExhaustive(t *testing.T) {
	v := adjacentRule{8, 4, 8}
	ok, fail, ambiguous := 0, 0, 0
	for code := range 859375 {
		var x, y [4]int
		y[0] = code%11 - 5
		f := code / 11
		for i := range x {
			x[i] = f%5 - 2
			f /= 5
			if i > 0 {
				y[i] = f%5 - 2
				f /= 5
			}
		}
		var z [3]int
		for i := range z {
			z[i] = x[i] + v.a*y[i] + v.b*(x[i+1]+v.a*y[i+1])
		}
		r, s := v.decode(z)
		if r[0] != x[0] {
			t.Fatal("low digit", v, x, y, z, r, s)
		}
		if oddAbs(s[0])+5 < v.d {
			if r != x || s != y {
				t.Fatal("accepted wrong endpoint", x, y, z, r, s)
			}
			ok++
		} else {
			fail++
			if r != x || s != y {
				ambiguous++
			}
		}
	}
	if ok+fail != 859375 || min(ok, fail, ambiguous) == 0 {
		t.Fatal(ok, fail, ambiguous)
	}
	t.Log("accepted", ok, "rejected", fail, "changed", ambiguous)
}

// A single absolute tail covers any of the four ordinary trit dot
// products. Union bounds require no independence among the four.
func adjacentRisk(k int, v adjacentRule) (lo, hi float64) {
	const top = 1 << 24
	p := make([]float64, 2*k+3)
	pos := k + 1
	p[pos] = 1
	for i := 1; i <= k; i++ {
		prev := 0.0
		for j := pos - i; j <= pos+i; j++ {
			prev, p[j] = p[j], (2*prev+5*p[j]+2*p[j+1])/9
		}
	}
	sums := make([]float64, k+2)
	for i := k; i > 0; i-- {
		sums[i] = sums[i+1] + 2*p[pos+i]
	}
	tail := func(th int) float64 {
		if th < 1 {
			return 1
		}
		if th > k {
			return 0
		}
		return sums[th]
	}
	ceil := func(x int) int {
		if x <= 0 {
			return 0
		}
		return (x-1)/(v.a*v.b) + 1
	}
	hi = 1
	for s := 0; s <= k; s++ {
		d := s * (v.a + v.b + 1)
		e := 3 * sums[s+1]
		lo = max(lo, tail(ceil(top+d))-e)
		hi = min(hi, tail(ceil(top-d))+e)
	}
	return lo, min(1, 2*hi)
}

func TestAdjacentRisk(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152} {
		for _, binary := range []bool{false, true} {
			v := adjacentChoice(k, binary)
			lo, hi := adjacentRisk(k, v)
			if !(0 < lo && lo <= hi && hi <= 1) {
				t.Fatal(k, v, lo, hi)
			}
			t.Log(k, v, lo*884736, hi*884736)
		}
	}
}
