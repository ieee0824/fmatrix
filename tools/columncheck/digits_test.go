package main

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkDigitsLimit(t *testing.T, p digitPlan, grid bool) {
	r := num(0)
	for range p.d {
		r.Mul(r, p.q)
		r.Add(r, num(1))
	}
	r.Mul(r, p.base)
	if grid {
		r.Add(r, power(root(p.q, p.m), p.s-1))
		r.Add(r, num(1))
	} else {
		d := new(big.Int).Quo(p.base, num(2))
		r.Add(r, d.Mul(d, num(p.s-1+(p.m-1)*(p.d-1))))
		r.Add(r, num(2))
	}
	if p.cost().Cmp(p.lower()) < 0 || p.cost().Cmp(r) > 0 {
		t.Fatal(p.k, p.n, p.m, p.cost(), r, p.lower())
	}
}

func TestDigitsSmall(t *testing.T) {
	for _, shape := range [][3]int{{1, 3, 2}, {1, 5, 3}, {1, 7, 3}, {1, 8, 3}, {2, 5, 2}, {2, 5, 3}, {1, 9, 2}} {
		k, n, m := shape[0], shape[1], shape[2]
		for _, grid := range []bool{false, true} {
			if grid && n/m != 1 {
				continue
			}
			p := compileDigits(k, n, m, grid)
			checkDigitsLimit(t, p, grid)
			count := int(power(p.q, p.n).Int64())
			x := make([]int, p.n)
			for i := range count {
				v := i
				for j := range x {
					x[j] = v%(2*k+1) - k
					v /= 2*k + 1
				}
				if y := p.decode(p.encode(x)); !slices.Equal(y, x) {
					t.Fatal(k, n, m, grid, x, y)
				}
			}
		}
	}
}

func TestDigitsGeneral(t *testing.T) {
	rng := rand.New(rand.NewPCG(88414, 2013))
	for _, k := range []int{1, 4, 13, 330, 331, 512, 1024, 2048, 4096} {
		for m := 2; m <= 8; m++ {
			for n := m + 1; n <= 36; n++ {
				if n%m == 0 {
					continue
				}
				for _, grid := range []bool{false, true} {
					if grid && n/m != 1 {
						continue
					}
					p := compileDigits(k, n, m, grid)
					checkDigitsLimit(t, p, grid)
					x := make([]int, n)
					for trial := range 10 {
						for i := range x {
							x[i] = rng.IntN(2*k+1) - k
							if trial < 2 {
								x[i] = k * (1 - 2*trial)
							}
						}
						if y := p.decode(p.encode(x)); !slices.Equal(y, x) {
							t.Fatal(k, n, m, grid, x, y)
						}
					}
				}
			}
		}
	}
}

func TestDigitsEight(t *testing.T) {
	for i, k := range []int{330, 331} {
		p := compileDigits(k, 8, 3, false)
		if p.cost().Int64() != []int64{50345, 51168}[i] {
			t.Fatal(k, p.cost())
		}
	}
}
