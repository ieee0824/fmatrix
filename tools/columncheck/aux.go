package main

import (
	"fmt"
	"math/big"
)

// auxCheck keeps the checks for g=r*s+1 groups in s rows.
// Each ambiguous digit can take m=u^s values.
type auxCheck struct {
	u, m, s, r, g int
	rows          [][]*big.Int
}

func newAuxCheck(u, s, r int) *auxCheck {
	if u < 2 || u > 65536 || s < 1 || s > 8 || r < 1 || r > 16 || power(num(u), s).Cmp(num(65536)) > 0 {
		panic("auxiliary sample shape")
	}
	p := &auxCheck{u: u, m: int(power(num(u), s).Int64()), s: s, r: r, g: r*s + 1, rows: make([][]*big.Int, s)}
	for i := range s {
		row := lzeros(p.g)
		row[i].SetInt64(1)
		row[i+1].SetInt64(int64(u))
		c := num(u)
		for j := 1; j < r; j++ {
			c.Mul(c, num(p.m))
			row[s*j+1+i].Set(c)
		}
		p.rows[i] = row
	}
	return p
}

func (p *auxCheck) price() *big.Int {
	largest := num(0)
	for _, row := range p.rows {
		total := num(0)
		for _, a := range row {
			total.Add(total, new(big.Int).Abs(a))
		}
		if largest.Cmp(total) < 0 {
			largest.Set(total)
		}
	}
	return largest
}

func auxLower(m, g, s int) *big.Int {
	// ceil((m^(g/s)-1)/(m-1)) with the real root rounded up first.
	n := root(power(num(m), g), s)
	n.Add(n, num(m-3))
	return n.Quo(n, num(m-1))
}

func (p *auxCheck) encode(h []int) []*big.Int {
	if len(h) != p.g {
		panic("auxiliary input shape")
	}
	z := lzeros(p.s)
	for i, row := range p.rows {
		for j, a := range row {
			z[i].Add(z[i], ltimes(a, num(h[j])))
		}
	}
	return z
}

// decode is for actual base-m digits. For verifying proposed answers,
// equality of encode on signed answers suffices, without decoding.
func (p *auxCheck) decode(z []*big.Int) []int {
	if len(z) != p.s {
		panic("auxiliary output shape")
	}
	v := num(0)
	for i := p.s - 1; i >= 0; i-- {
		v.Mul(v, num(-p.u))
		v.Add(v, z[i])
	}
	h := make([]int, p.g)
	h[0] = int(v.Mod(v, num(p.m)).Int64())
	rem := num(0)
	for i, y := range z {
		v.Sub(y, num(h[i]))
		v.DivMod(v, num(p.u), rem)
		if rem.Sign() != 0 {
			panic("missing low check digit")
		}
		for j := range p.r {
			v.DivMod(v, num(p.m), rem)
			h[j*p.s+i+1] = int(rem.Int64())
		}
		if v.Sign() != 0 {
			panic("extra high check digit")
		}
	}
	return h
}

type auxShape struct{ k, a, b, s, r int }

func auxShapes() []auxShape {
	var out []auxShape
	for _, v := range []struct {
		k, a, b int
		levels  [][2]int
	}{
		{768, 624, 312, [][2]int{{1, 7}, {1, 8}, {2, 3}, {2, 4}}},
		{1024, 816, 204, [][2]int{{1, 3}, {1, 4}, {2, 3}, {2, 4}, {2, 5}, {4, 4}}},
		{1536, 1152, 144, [][2]int{{1, 2}, {1, 3}, {2, 2}, {3, 2}, {6, 2}}},
		{2048, 1536, 96, [][2]int{{1, 1}, {1, 2}, {2, 1}, {4, 1}, {8, 1}}},
	} {
		for _, l := range v.levels {
			out = append(out, auxShape{v.k, v.a, v.b, l[0], l[1]})
		}
	}
	return out
}

func (v auxShape) setup() (*auxCheck, int, int) {
	t := v.a / v.b
	if t < 2 || v.a%v.b != 0 || v.b%t != 0 {
		panic("invalid pair")
	}
	d, m := v.b/t, t*t
	x := (max(v.b*(t-1), m-1) + 1) / 2
	y := (max(d*(m-1), t-1) + 1) / 2
	if x+y > v.k || max(2*x, 2*y) >= v.a {
		panic("witness too large")
	}
	u := int(root(num(m), v.s).Int64())
	p := newAuxCheck(u, v.s, v.r)
	if p.m != m {
		panic("inexact root")
	}
	return p, x, y
}

func showAux() {
	fmt.Println("k,a,b,m,groups,checks,witness_x,witness_y,price,count_lower,price_times_k,price_times_support,all_fit,support_fit,next_count_lower,mac_numerator,mac_denominator")
	for _, v := range auxShapes() {
		p, x, y := v.setup()
		cost := p.price()
		lower := auxLower(p.m, p.g, p.s)
		if cost.Cmp(lower) != 0 {
			panic("not sharp")
		}
		raw, guarded := ltimes(cost, num(v.k)), ltimes(cost, num(min(v.k, v.a-1)))
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%s,%s,%s,%s,%t,%t,%s,%d,%d\n",
			v.k, v.a, v.b, p.m, p.g, p.s, x, y, cost, lower, raw, guarded, raw.Cmp(num(1<<24)) <= 0, guarded.Cmp(num(1<<24)) <= 0, auxLower(p.m, p.g+1, p.s), 2*p.g+p.s, 6*p.g)
	}
}
