package main

import "math/big"

// Place additional private digits above the chain. A mixed basis is
// useful for two observations at finite K.
type highPlan struct {
	chainPlan
	radix, span []*big.Int
	period      *big.Int
}

func (c chainPlan) high() highPlan {
	p := highPlan{chainPlan: c, radix: make([]*big.Int, c.m), span: make([]*big.Int, c.m)}
	for i := range c.m {
		p.radix[i] = new(big.Int).Set(c.a)
	}
	if c.m == 2 && c.t > 0 {
		// For fixed second spacing, use the smallest possible first.
		// Compare a short interval around the square root.
		best := new(big.Int)
		for r := max(1, int(c.a.Int64())-4); r <= int(c.a.Int64())+4; r++ {
			left := (2*c.k + r) / r
			trial := highPlan{chainPlan: c, radix: []*big.Int{num(left), num(r)}, span: make([]*big.Int, 2)}
			trial.fill()
			cost := trial.cost()
			if best.Sign() != 0 && best.Cmp(cost) <= 0 {
				continue
			}
			best = cost
			p.radix[0], p.radix[1] = num(left), num(r)
		}
	}
	p.fill()
	return p
}

func (p *highPlan) fill() {
	product := num(1)
	for i := p.m - 1; i >= 0; i-- {
		// Least multiple of the suffix product that covers [-K,K].
		n := new(big.Int).Quo(num(2*p.k), product)
		n.Add(n, num(1))
		p.span[i] = n.Mul(n, product)
		product.Mul(product, p.radix[i])
	}
	p.period = product
}

func (p highPlan) cost() *big.Int {
	high := num(0)
	for range p.t {
		high.Mul(high, p.q)
		high.Add(high, num(1))
	}
	best := num(0)
	for i, b := range p.radix {
		u := new(big.Int).Mul(p.span[i], high)
		u.Add(u, num(1))
		u.Mul(u, b)
		u.Add(u, num(1))
		if u.Cmp(best) > 0 {
			best.Set(u)
		}
	}
	return best
}

func (p highPlan) encode(x []int) []*big.Int {
	z := make([]*big.Int, p.m)
	for i, b := range p.radix {
		u := num(0)
		for j := p.t - 1; j >= 0; j-- {
			u.Mul(u, p.q)
			u.Add(u, num(x[p.m+1+i*p.t+j]))
		}
		u.Mul(u, p.span[i])
		u.Add(u, num(x[i+1]))
		u.Mul(u, b)
		z[i] = u.Add(u, num(x[i]))
	}
	return z
}
func (p highPlan) decode(z []*big.Int) []int {
	x := make([]int, p.size())
	v := num(0)
	for i := p.m - 1; i >= 0; i-- {
		v.Mul(v, p.radix[i])
		v.Sub(z[i], v)
	}
	x[0] = int(centered(v, p.period).Int64())
	for i, b := range p.radix {
		v.Sub(z[i], num(x[i]))
		v.Quo(v, b)
		next := centered(v, p.span[i])
		x[i+1] = int(next.Int64())
		v.Sub(v, next)
		v.Quo(v, p.span[i])
		for j := range p.t {
			digit := centered(v, p.q)
			x[p.m+1+i*p.t+j] = int(digit.Int64())
			v.Sub(v, digit)
			v.Quo(v, p.q)
		}
	}
	return x
}
