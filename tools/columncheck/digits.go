package main

import (
	"fmt"
	"math/big"
)

// One width b handles all the shared columns. Its radix expansion
// represents the actual positional weight, not the input digit.
// Coefficient and observation widths are unrestricted big.Int here.
type digitPlan struct {
	*plan
	base, shared *big.Int
}

func compileDigits(k, n, m int, grid bool) digitPlan {
	if k < 1 || k > 4096 || m < 2 || m > 8 || n <= m || n > 36 || n%m == 0 {
		panic("digit study shape")
	}
	p := &plan{k: k, n: n, m: m, d: n / m, s: n % m, q: num(2*k + 1)}
	// Iterate rows of coefficients in contiguous order. Private
	// coordinates come first, followed by the s shared coordinates.
	p.matrix = make([][]*big.Int, m)
	for i := range m {
		row := make([]*big.Int, n)
		for j := range row {
			row[j] = num(0)
		}
		p.matrix[i] = row
	}
	b := root(power(p.q, p.s), m)
	shared := p.q
	if grid {
		if p.d != 1 {
			panic("grid is for a single private digit per row")
		}
		g := root(p.q, m)
		b = power(g, p.s)
		shared = power(g, m)
		for i, row := range p.matrix {
			row[i].Set(b)
			if i > 0 {
				row[i-1].SetInt64(-1)
			}
		}
		for j := range p.s {
			i := m * j / p.s
			p.matrix[i][m+j].Set(power(g, m*j-i*p.s))
		}
		return digitPlan{p, b, shared}
	}
	// Balanced b-adic digits c[place][power] of q^power.
	c := make([][]*big.Int, m)
	for i := range m {
		c[i] = make([]*big.Int, max(p.d, p.s))
	}
	for j := range c[0] {
		z := power(p.q, j)
		for i := range m {
			c[i][j] = centered(z, b)
			z.Sub(z, c[i][j])
			z.Quo(z, b)
		}
	}
	for i, row := range p.matrix {
		for j := range p.d {
			row[i*p.d+j].Mul(b, power(p.q, j))
		}
		for j := range p.s {
			row[m*p.d+j].Set(c[i][j])
		}
		for h := 0; h < i; h++ {
			for j := range p.d {
				row[h*p.d+j].Neg(c[i-h-1][j])
			}
		}
	}
	return digitPlan{p, b, shared}
}

func (p digitPlan) decode(z []*big.Int) []int {
	x := make([]int, p.n)
	top := num(0)
	for i := p.m - 1; i >= 0; i-- {
		top.Mul(top, p.base)
		top.Add(top, z[i])
	}
	top = centered(top, power(p.base, p.m))
	for j := range p.s {
		digit := centered(top, p.shared)
		x[p.d*p.m+j] = int(digit.Int64())
		top.Sub(top, digit)
		top.Quo(top, p.shared)
	}
	for i, row := range p.matrix {
		u := new(big.Int).Set(z[i])
		// Ignore the current private block (still zero). Later private
		// blocks have zero coefficients in this row.
		for j, v := range row {
			if x[j] != 0 {
				u.Sub(u, new(big.Int).Mul(v, num(x[j])))
			}
		}
		u.Quo(u, p.base)
		for j := range p.d {
			v := centered(u, p.q)
			x[i*p.d+j] = int(v.Int64())
			u.Sub(u, v)
			u.Quo(u, p.q)
		}
	}
	return x
}

func showDigits() {
	fmt.Println("k,columns,observations,private,shared,lower,crt,base,balanced,grid")
	for _, k := range append([]int{330, 331}, lengths...) {
		for _, shape := range shapes {
			n, m := shape[0], shape[1]
			if n%m == 0 {
				continue
			}
			plan := design(k, n, m)
			p := compileDigits(k, n, m, false)
			grid := ""
			if p.d == 1 {
				grid = compileDigits(k, n, m, true).cost().String()
			}
			fmt.Printf("%d,%d,%d,%d,%d,%s,%s,%s,%s,%s\n", k, n, m, p.d, p.s, p.lower(), plan.cost(), p.base, p.cost(), grid)
		}
	}
}
