package main

import (
	"fmt"
	"math/big"
)

// For m+1 outputs in m observations the minimum of the maximum
// coefficient row norm is exactly 1+ceil((2K+1)^(1/m)). Each row
// can also carry t ordinary low digits before its adjacent pair.
type chainPlan struct {
	k, m, t int
	q, a    *big.Int
}

func newChain(k, m, t int) chainPlan {
	q := num(2*k + 1)
	return chainPlan{k, m, t, q, root(q, m)}
}
func (c chainPlan) cost() *big.Int {
	n := new(big.Int).Add(c.a, num(1))
	for range c.t {
		n.Mul(n, c.q)
		n.Add(n, num(1))
	}
	return n
}

// First m+1 entries are the chain, followed by t private low digits
// per observation, ordered from least to most significant.
func (c chainPlan) size() int { return c.m + 1 + c.m*c.t }
func (c chainPlan) encode(x []int) []*big.Int {
	z := make([]*big.Int, c.m)
	for i := range z {
		v := new(big.Int).Mul(c.a, num(x[i+1]))
		v.Add(v, num(x[i]))
		for j := c.t - 1; j >= 0; j-- {
			v.Mul(v, c.q)
			v.Add(v, num(x[c.m+1+c.t*i+j]))
		}
		z[i] = v
	}
	return z
}
func (c chainPlan) decode(z []*big.Int) []int {
	result := make([]int, c.size())
	pairs := make([]*big.Int, c.m)
	for i, n := range z {
		r := new(big.Int).Set(n)
		for j := range c.t {
			low := centered(r, c.q)
			result[c.m+1+c.t*i+j] = int(low.Int64())
			r.Sub(r, low)
			r.Quo(r, c.q)
		}
		pairs[i] = r
	}
	// x_0 = z_0 - a*z_1 + ... + (-a)^m*x_m, with the low
	// digits already removed. A single centered remainder suffices.
	tail := num(0)
	for i := c.m - 1; i >= 0; i-- {
		tail.Mul(tail, c.a)
		tail.Sub(pairs[i], tail)
	}
	v := centered(tail, power(c.a, c.m))
	result[0] = int(v.Int64())
	for i, r := range pairs {
		v.Sub(r, v)
		v.Quo(v, c.a)
		result[i+1] = int(v.Int64())
	}
	return result
}

func showChain() {
	fmt.Println("k,columns,observations,private_extra,base,volume_lower,low,radices,high")
	for _, k := range lengths {
		for m := 1; m <= 8; m++ {
			for t := range 2 {
				c := newChain(k, m, t)
				baseline := plan{k: k, n: c.size(), m: m, q: c.q}
				h := c.high()
				fmt.Printf("%d,%d,%d,%d,%s,%s,%s,%v,%s\n", k, c.size(), m, t, c.a, baseline.lower(), c.cost(), h.radix, h.cost())
			}
		}
	}
}
