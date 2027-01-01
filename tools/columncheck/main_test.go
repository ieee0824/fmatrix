package main

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func check(t *testing.T, p *plan, x []int) {
	z := p.encode(x)
	if y := p.decode(z); !slices.Equal(x, y) {
		t.Fatalf("K %d n %d m %d factors %v: %v became %v", p.k, p.n, p.m, p.mod, x, y)
	}
}

func TestAllSmallColumns(t *testing.T) {
	for k := 1; k <= 2; k++ {
		for n := 1; n <= 9-2*k; n++ {
			count := int(power(num(2*k+1), n).Int64())
			for m := 1; m <= min(n, 6); m++ {
				p := design(k, n, m)
				x := make([]int, n)
				for code := range count {
					z := code
					for i := range x {
						x[i] = z%(2*k+1) - k
						z /= 2*k + 1
					}
					check(t, p, x)
				}
			}
		}
	}
}

func TestColumnBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(17451, 45131))
	for _, k := range lengths {
		for _, shape := range append(slices.Clone(shapes), [2]int{32, 1}, [2]int{29, 6}) {
			p := design(k, shape[0], shape[1])
			goal := power(p.q, p.n)
			lower, cost := p.lower(), p.cost()
			before := new(big.Int).Sub(lower, num(1))
			for i, price := range []*big.Int{before, lower, cost} {
				count := new(big.Int).Mul(price, num(2*k))
				count.Add(count, num(1))
				if (power(count, p.m).Cmp(goal) < 0) != (i == 0) {
					t.Fatal(k, shape, price)
				}
			}
			if p.s == 0 && lower.Cmp(cost) != 0 {
				t.Fatal("positional case", p)
			}
			x := make([]int, p.n)
			for it := range 90 {
				for j := range x {
					x[j] = rng.IntN(2*k+1) - k
					if it < 2 {
						x[j] = k * (1 - 2*it)
					}
				}
				check(t, p, x)
			}
		}
	}
}

func TestRightOperand(t *testing.T) {
	// Directly pack each row of the ternary right matrix, then
	// multiply the columns by the same random left row.
	rng := rand.New(rand.NewPCG(41053, 152))
	for _, shape := range shapes {
		p := design(67, shape[0], shape[1])
		x, b := make([]int, p.n), make([]int, p.n)
		z := make([]*big.Int, p.m)
		for i := range z {
			z[i] = num(0)
		}
		for range p.k {
			a := rng.IntN(3) - 1
			for j := range b {
				b[j] = rng.IntN(3) - 1
				x[j] += a * b[j]
			}
			for i, w := range p.encode(b) {
				z[i].Add(z[i], w.Mul(w, num(a)))
			}
		}
		if y := p.decode(z); !slices.Equal(x, y) {
			t.Fatal(shape, x, y)
		}
	}
}
