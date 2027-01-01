package main

import (
	"fmt"
	"math/big"
)

// A finite witness generator for the large-width construction.
// Approximate real parameters by upper dyadic endpoints only in the
// design step. Integer identities, bounds and recovery are checked
// on the actual witness, without assumptions on parameter rounding.
type liftPlan struct {
	m, t, s       int
	q, R, a       *big.Int
	row, p, W     []*big.Int
	V, d, columns [][]*big.Int
	r, n          *big.Rat
}

func lplus(a, b *big.Int) *big.Int  { return new(big.Int).Add(a, b) }
func lminus(a, b *big.Int) *big.Int { return new(big.Int).Sub(a, b) }
func ltimes(a, b *big.Int) *big.Int { return new(big.Int).Mul(a, b) }
func lquo(a, b *big.Int) *big.Int {
	ans, mod := new(big.Int).QuoRem(a, b, new(big.Int))
	if mod.Sign() != 0 {
		panic("lift division not exact")
	}
	return ans
}

func lceil(x *big.Rat) *big.Int {
	a, r := new(big.Int).DivMod(x.Num(), x.Denom(), new(big.Int))
	if r.Sign() != 0 {
		a.Add(a, num(1))
	}
	return a
}
func lfloor(x *big.Rat) *big.Int { return new(big.Int).Div(x.Num(), x.Denom()) }
func lround(x *big.Rat) *big.Int { return lfloor(new(big.Rat).Add(x, big.NewRat(1, 2))) }
func lreal(x *big.Int) *big.Rat  { return new(big.Rat).SetInt(x) }
func lroot(q *big.Int, j, d int) *big.Rat {
	const bits = 96
	return new(big.Rat).SetFrac(root(new(big.Int).Lsh(power(q, j), bits*uint(d)), d), new(big.Int).Lsh(num(1), bits))
}
func lzeros(n int) []*big.Int {
	out := make([]*big.Int, n)
	for i := range out {
		out[i] = num(0)
	}
	return out
}
func ldot(x, y []*big.Int) *big.Int {
	if len(x) != len(y) {
		panic("lift dimensions")
	}
	total := num(0)
	for i, a := range x {
		total.Add(total, ltimes(a, y[i]))
	}
	return total
}
func ladd(x, y []*big.Int, amount *big.Int) {
	for i, a := range x {
		a.Add(a, ltimes(y[i], amount))
	}
}

func (c *liftPlan) solve(value *big.Int, theta *big.Rat) []*big.Int {
	m, a := c.m, c.a
	out := lzeros(m)
	rest := new(big.Int).Set(value)
	for i := m - 2; i >= 0; i-- {
		u := lquo(c.row[i], power(a, m-2-i))
		inv := new(big.Int).ModInverse(u, a)
		if inv == nil {
			panic("non-unit in lifting step")
		}
		x := ltimes(rest, inv)
		if theta == nil {
			out[i] = centered(x, a)
		} else {
			ratio := new(big.Rat).SetFrac(c.R, c.p[i])
			limit := lfloor(ratio.Mul(ratio, theta))
			out[i] = lminus(limit, new(big.Int).Mod(lminus(limit, x), a))
		}
		rest = lquo(lminus(rest, ltimes(out[i], u)), a)
	}
	out[m-1] = rest
	if ldot(c.row, out).Cmp(value) != 0 {
		panic("wrong projection")
	}
	return out
}

func makeLift(q *big.Int, m, t, s int) *liftPlan {
	if q.Sign() < 1 || q.Bit(0) != 1 || m < 2 || m > 8 || t < 2 || t > 5 || s < 1 || s >= m {
		panic("lift sample shape")
	}
	r, n := lroot(q, s, m), lroot(q, m-s, m*m)
	a := lminus(lfloor(r), num(1))
	if a.Bit(0) == 0 {
		a.Sub(a, num(1))
	}
	if n.Cmp(big.NewRat(16, 1)) < 0 || a.Cmp(num(3)) < 0 {
		panic("lift width too small")
	}
	last := m - 1
	c := &liftPlan{m: m, t: t, s: s, q: q, R: power(q, t-1), a: a, row: lzeros(m), p: lzeros(last),
		V: make([][]*big.Int, last), d: make([][]*big.Int, last), r: r, n: n}
	theta := new(big.Rat).Sub(r, lreal(a))
	eta := new(big.Rat).Sub(theta, new(big.Rat).Quo(big.NewRat(3, 1), n))
	z := num(1)
	for lreal(z).Cmp(n) < 0 {
		z.Lsh(z, 1)
	}
	c.row[last] = power(a, last)
	for i := range last {
		b := num(0)
		if i == 0 {
			c.p[i] = lceil(new(big.Rat).Quo(lreal(z), theta))
			b = lplus(ltimes(a, c.p[i]), z)
		} else {
			c.p[i] = lceil(new(big.Rat).Quo(lreal(ltimes(z, c.p[i-1])), eta))
			b = lfloor(new(big.Rat).Mul(r, lreal(c.p[i])))
		}
		v := lzeros(m)
		v[i].Set(a)
		v[last].Neg(b)
		for h := range i {
			k := lfloor(new(big.Rat).Mul(eta, new(big.Rat).SetFrac(c.p[i], c.p[h])))
			if h == i-1 && k.Cmp(z) != 0 {
				panic("neighbor spacing")
			}
			v[h].Neg(k)
		}
		c.V[i] = v
		c.row[i] = lquo(new(big.Int).Neg(ldot(v, c.row)), a)
		if ldot(c.row, v).Sign() != 0 {
			panic("direction survives projection")
		}
	}
	high := ltimes(c.R, power(q, s))
	c.W = c.solve(high, new(big.Rat).Sub(theta, new(big.Rat).Inv(n)))
	// Compare W_m with R times the real m-th root of q^s.
	if c.W[last].Sign() <= 0 || power(c.W[last], m).Cmp(ltimes(power(c.R, m), power(q, s))) < 0 {
		panic("last digit too small")
	}
	before := ltimes(c.row[last], c.W[last])
	for i := range last {
		exact := make([]*big.Rat, i+1)
		exact[i] = new(big.Rat).SetFrac(ltimes(c.p[i], before), ltimes(c.row[i], a))
		if exact[i].Cmp(lreal(c.R)) < 0 {
			panic("diagonal below period")
		}
		for h := i - 1; h >= 0; h-- {
			b := lreal(ltimes(c.p[i], c.W[h]))
			for j := h + 1; j <= i; j++ {
				b.Add(b, new(big.Rat).Mul(lreal(c.V[j][h]), exact[j]))
			}
			exact[h] = b.Quo(b.Neg(b), lreal(a))
		}
		c.d[i] = lzeros(i + 1)
		H := lzeros(m)
		ladd(H, c.W, c.p[i])
		for h, x := range exact {
			c.d[i][h] = lround(x)
			ladd(H, c.V[h], c.d[i][h])
		}
		if c.d[i][i].Cmp(c.R) < 0 || ldot(c.row, H).Cmp(ltimes(c.p[i], high)) != 0 {
			panic("rounded diagonal")
		}
		c.columns = append(c.columns, H)
		before.Add(before, ltimes(c.row[i], c.W[i]))
	}
	c.columns = append(c.columns, c.W)
	for j := range t + s - 1 {
		c.columns = append(c.columns, c.solve(power(q, j), nil))
	}
	for i := range last {
		for j := range t - 1 {
			col := lzeros(m)
			ladd(col, c.V[i], power(q, j))
			c.columns = append(c.columns, col)
		}
	}
	if len(c.columns) != t*m+s {
		panic("column count")
	}
	return c
}

func (c *liftPlan) cost() *big.Int {
	rows := lzeros(c.m)
	best := num(0)
	for _, col := range c.columns {
		for i, a := range col {
			rows[i].Add(rows[i], new(big.Int).Abs(a))
			if rows[i].Cmp(best) > 0 {
				best.Set(rows[i])
			}
		}
	}
	return best
}
func (c *liftPlan) encode(x []*big.Int) []*big.Int {
	z := lzeros(c.m)
	for j, col := range c.columns {
		ladd(z, col, x[j])
	}
	return z
}

func (c *liftPlan) decode(z []*big.Int) []*big.Int {
	last := c.m - 1
	out := lzeros(len(c.columns))
	value := ldot(c.row, z)
	work := lzeros(c.m)
	ladd(work, z, num(1))
	index := c.m
	for range c.t + c.s - 1 {
		out[index] = centered(value, c.q)
		value = lquo(lminus(value, out[index]), c.q)
		ladd(work, c.columns[index], new(big.Int).Neg(out[index]))
		index++
	}
	ladd(work, c.W, new(big.Int).Neg(value))
	for i := last - 1; i >= 0; i-- {
		h := lquo(work[i], c.a)
		ladd(work, c.V[i], new(big.Int).Neg(h))
		for j := i + 1; j < last; j++ {
			h.Sub(h, ltimes(c.d[j][i], out[j]))
		}
		private := centered(h, c.d[i][i])
		out[i] = lquo(lminus(h, private), c.d[i][i])
		value.Sub(value, ltimes(c.p[i], out[i]))
		for j := range c.t - 1 {
			digit := centered(private, c.q)
			out[index+i*(c.t-1)+j] = digit
			private = lquo(lminus(private, digit), c.q)
		}
		if private.Sign() != 0 {
			panic("private digits not exhausted")
		}
	}
	if work[last].Sign() != 0 {
		panic("reconstruction outside image")
	}
	out[last] = value
	return out
}

func liftSample(m, t, s, e int) *liftPlan {
	q := lplus(new(big.Int).Lsh(num(3), uint(e*m*m-1)), num(1))
	return makeLift(q, m, t, s)
}
func (c *liftPlan) summary() (*big.Int, *big.Int, float64) {
	width := root(power(c.q, len(c.columns)), c.m)
	low := new(big.Int).Quo(lplus(width, lminus(c.q, num(3))), lminus(c.q, num(1)))
	p := c.cost()
	if p.Cmp(low) < 0 {
		panic("below counting bound")
	}
	// n * (P/R-r) using the design approximations for display only.
	extra := new(big.Rat).Sub(new(big.Rat).SetFrac(p, c.R), c.r)
	v, _ := extra.Mul(extra, c.n).Float64()
	return low, p, v
}
func showLift() {
	fmt.Println("observations,private,shared,e,q_bits,lower,price,normalized_excess")
	for m := 2; m <= 5; m++ {
		for t := 2; t <= 3; t++ {
			for s := 1; s < m; s++ {
				for _, e := range []int{5, 8, 10, 13} {
					c := liftSample(m, t, s, e)
					low, p, v := c.summary()
					fmt.Printf("%d,%d,%d,%d,%d,%s,%s,%.8g\n", m, t, s, e, c.q.BitLen(), low, p, v)
				}
			}
		}
	}
}
