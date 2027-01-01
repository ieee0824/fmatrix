package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestAuxPrices(t *testing.T) {
	rng := rand.New(rand.NewPCG(118858, 61))
	n := 0
	for _, v := range auxShapes() {
		p, _, _ := v.setup()
		cost := p.price()
		if cost.Cmp(auxLower(p.m, p.g, p.s)) != 0 {
			t.Fatal("price", v, cost)
		}
		upper := ltimes(num(p.m-1), cost)
		total := power(num(p.m), p.g)
		if power(lplus(upper, num(1)), p.s).Cmp(total) < 0 || power(lminus(upper, num(p.m-2)), p.s).Cmp(total) >= 0 {
			t.Fatal("count", v)
		}
		h := make([]int, p.g)
		for i := range 500 {
			for j := range h {
				switch i {
				case 0:
					h[j] = 0
				case 1:
					h[j] = p.m - 1
				case 2:
					h[j] = (j % 2) * (p.m - 1)
				default:
					h[j] = rng.IntN(p.m)
				}
			}
			z := p.encode(h)
			if !slices.Equal(p.decode(z), h) {
				t.Fatal(v, h, z, p.decode(z))
			}
			n++
		}
	}
	p := newAuxCheck(4, 2, 4)
	if p.price().Int64() != 17477 || auxLower(16, 10, 2).Int64() != 69905 {
		t.Fatal(p)
	}
	for i, row := range [][]int{{1, 4, 0, 64, 0, 1024, 0, 16384, 0}, {0, 1, 4, 0, 64, 0, 1024, 0, 16384}} {
		for j, a := range row {
			if p.rows[i][j].Int64() != int64(a) {
				t.Fatal(i, j, p.rows[i][j])
			}
		}
	}
	t.Log("shapes", len(auxShapes()), "round trips", n)
}

func TestAuxExhaustive(t *testing.T) {
	n := 0
	for _, v := range [][3]int{{2, 1, 6}, {3, 1, 5}, {2, 2, 3}, {3, 2, 2}, {2, 3, 1}, {2, 4, 1}} {
		p := newAuxCheck(v[0], v[1], v[2])
		h := make([]int, p.g)
		for i := range int(power(num(p.m), p.g).Int64()) {
			a := i
			for j := range h {
				h[j], a = a%p.m, a/p.m
			}
			z := p.encode(h)
			if !slices.Equal(p.decode(z), h) {
				t.Fatal(v, h, z)
			}
			n++
		}
	}
	t.Log("exhaustive", n)
}

// Disjoint supports let us set both inner products independently.
// Compute the two main products from actual ternary entries, not
// by evaluating a matrix of relations on the proposed answers.
func TestAuxSameProduct(t *testing.T) {
	n := 0
	for _, v := range auxShapes() {
		p, x, y := v.setup()
		a, b := v.a, v.b
		ratio, d := a/b, b/(a/b)
		var first [2]int
		var offset int
		for h := range p.m {
			q, r := h/ratio, h%ratio
			wantX := [3]int{0, b*(ratio-1)/2 - b*r, h - (p.m-1)/2}
			wantY := [3]int{d*h - d*(p.m-1)/2, (ratio-1)/2 - q, 0}
			var gotX, gotY [3]int
			var z [2]int
			trit := func(target, idx int) int {
				if target > idx {
					return 1
				}
				if -target > idx {
					return -1
				}
				return 0
			}
			for k := range v.k {
				var c [3]int
				left := 0
				for j := range 3 {
					if k < x {
						left = 1
						c[j] = trit(wantX[j], k)
						gotX[j] += c[j]
					} else if k < x+y {
						left = a
						c[j] = trit(wantY[j], k-x)
						gotY[j] += c[j]
					}
				}

				for j := range z {
					z[j] += left * (c[j] + b*c[j+1])
				}
			}
			if h == 0 {
				first = z
				offset = gotY[0]
			}
			if gotX != wantX || gotY != wantY || z != first || gotY[0] != offset+d*h {
				t.Fatal(v, h, gotX, gotY, z, first)
			}
			for j := range 3 {
				if max(x+gotX[j], x-gotX[j], y+gotY[j], y-gotY[j]) >= a {
					t.Fatal("guard", v, h)
				}
			}
			n++
		}
	}
	t.Log("constant main products", n)
}
