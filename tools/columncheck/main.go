// Command columncheck is an exact reference for right-side packing.
// General and chain studies use big.Int. The bounded 5-to-2
// reference in five.go uses checked sample widths with int64.
// The sample sizes and small coprime factors are bounded separately.
package main

import (
	"fmt"
	"math/big"
	"os"
)

type plan struct {
	k, n, m, d, s int
	q             *big.Int
	mod           []int
	matrix        [][]*big.Int
}

func num(x int) *big.Int               { return big.NewInt(int64(x)) }
func power(q *big.Int, d int) *big.Int { return new(big.Int).Exp(q, num(d), nil) }
func root(q *big.Int, r int) *big.Int {
	lo := num(0)
	hi := new(big.Int).Lsh(num(1), uint((q.BitLen()+r-1)/r))
	for new(big.Int).Sub(hi, lo).Cmp(num(1)) > 0 {
		z := new(big.Int).Add(lo, hi)
		z.Rsh(z, 1)
		if power(z, r).Cmp(q) >= 0 {
			hi = z
		} else {
			lo = z
		}
	}
	return hi
}
func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
func allowed(x int, list []int) bool {
	for _, y := range list {
		if gcd(x, y) != 1 {
			return false
		}
	}
	return true
}

// All m moduli occur in every shared column, and s different ones
// occur in any row. Evenly spaced offsets help distribute large factors.
func (p *plan) modulus(i, j int) int { return p.mod[(i+j*p.m/p.s)%p.m] }

func (p *plan) build(mod []int) {
	p.mod = mod
	p.matrix = make([][]*big.Int, p.m)
	for i := range p.m {
		row := make([]*big.Int, p.n)
		for j := range row {
			row[j] = num(0)
		}
		h := num(1)
		for j := range p.s {
			h.Mul(h, num(p.modulus(i, j)))
		}
		v := num(1)
		for j := 0; j < p.d-1; j++ {
			row[p.d*i+j].Set(v)
			v.Mul(v, p.q)
		}
		top := row[p.d*(i+1)-1]
		top.Mul(h, v)
		for j := range p.s {
			row[p.d*p.m+j].Quo(top, num(p.modulus(i, j)))
		}
		p.matrix[i] = row
	}
}

func (p *plan) cost() *big.Int {
	limit := num(0)
	for _, row := range p.matrix {
		sum := num(0)
		for _, a := range row {
			sum.Add(sum, new(big.Int).Abs(a))
		}
		if sum.Cmp(limit) > 0 {
			limit.Set(sum)
		}
	}
	return limit
}
func (p *plan) lower() *big.Int {
	n := root(power(p.q, p.n), p.m)
	n.Add(n, num(2*p.k-2))
	return n.Quo(n, num(2*p.k))
}

func design(k, n, m int) *plan {
	// Limits belong to the finite reference study. They bound the
	// integer loop counters, not the result or coefficient precision.
	if k < 1 || k > 4096 || m < 1 || m > 6 || n < m || n > 32 {
		panic("columncheck sample shape")
	}
	p := &plan{k: k, n: n, m: m, d: n / m, s: n % m, q: num(2*k + 1)}
	if p.s == 0 {
		p.build(nil)
		return p
	}
	if m == 2 {
		g := 1
		for g*(g+1) < 2*k+1 {
			g++
		}
		p.build([]int{g, g + 1})
		return p
	}
	// A guaranteed tuple, then a small search for lower finite costs.
	// No claim that the general finite search is optimal.
	r := int(root(p.q, m).Int64())
	factorial := 1
	for i := 2; i <= m; i++ {
		factorial *= i
	}
	a := r + (1-r%factorial+factorial)%factorial
	base := make([]int, m)
	for i := range base {
		base[i] = a + i*factorial
	}
	p.build(base)
	best := p.cost()
	for start := max(2, r-6); start <= r+2; start++ {
		mod := make([]int, 0, m)
		product := num(1)
		for j, x := 0, start; j < m; j++ {
			for !allowed(x, mod) || j == m-1 && new(big.Int).Mul(product, num(x)).Cmp(p.q) < 0 {
				x++
			}
			product.Mul(product, num(x))
			mod = append(mod, x)
			x++
		}
		trial := *p
		trial.build(mod)
		if c := trial.cost(); c.Cmp(best) < 0 {
			p = &trial
			best = c
		}
	}
	return p
}

// Work on a single row of dot products. By linearity the same matrix
// of coefficients can be applied to the right operand before the GEMM.
func (p *plan) encode(x []int) []*big.Int {
	z := make([]*big.Int, p.m)
	for i, row := range p.matrix {
		z[i] = num(0)
		for j, a := range row {
			z[i].Add(z[i], new(big.Int).Mul(num(x[j]), a))
		}
	}
	return z
}

func centered(x, mod *big.Int) *big.Int {
	v := new(big.Int).Mod(x, mod)
	if new(big.Int).Lsh(v, 1).Cmp(mod) > 0 {
		v.Sub(v, mod)
	}
	return v
}
func (p *plan) decode(z []*big.Int) []int {
	result := make([]int, p.n)
	top := make([]*big.Int, p.m)
	for i, u := range z {
		t := new(big.Int).Set(u)
		for j := 0; j < p.d-1; j++ {
			v := centered(t, p.q)
			result[i*p.d+j] = int(v.Int64())
			t.Sub(t, v)
			t.Quo(t, p.q)
		}
		top[i] = t
	}
	scale := power(p.q, p.d-1)
	for j := range p.s {
		// At modulus h_ij, all other shared columns and the high
		// private term disappear. Combine one congruence per row.
		x, period := num(0), num(1)
		for i, t := range top {
			mod := num(p.modulus(i, j))
			coeff := new(big.Int).Quo(p.matrix[i][p.m*p.d+j], scale)
			delta := new(big.Int).Mul(coeff, x)
			delta.Sub(t, delta)
			inv := new(big.Int).ModInverse(new(big.Int).Mul(coeff, period), mod)
			if inv == nil {
				panic("moduli not pairwise coprime")
			}
			delta.Mul(delta, inv)
			delta.Mod(delta, mod)
			x.Add(x, delta.Mul(delta, period))
			period.Mul(period, mod)
		}
		if period.Cmp(p.q) < 0 {
			panic("insufficient period")
		}
		result[p.d*p.m+j] = int(centered(x, period).Int64())
	}
	for i, t := range top {
		for j := range p.s {
			a := new(big.Int).Quo(p.matrix[i][p.m*p.d+j], scale)
			t.Sub(t, a.Mul(a, num(result[p.d*p.m+j])))
		}
		v := new(big.Int).Quo(p.matrix[i][p.d*(i+1)-1], scale)
		result[p.d*(i+1)-1] = int(t.Quo(t, v).Int64())
	}
	return result
}

var shapes = [][2]int{{3, 2}, {4, 2}, {5, 2}, {5, 3}, {7, 3}, {8, 3}, {9, 4}, {10, 4}, {11, 4}, {12, 5}, {13, 5}, {14, 5}}
var lengths = []int{512, 768, 1024, 1152, 1536, 2048, 4096}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "-maxima" {
		showMaxima()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-labels" {
		showLabels()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-frontier" {
		showFrontier()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-turns" {
		showTurns()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-strips" {
		showStrips()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-depth" {
		showDepth()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-spacing" {
		showSpacing()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-aux" {
		showAux()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-slope" {
		showSlope()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-seven" {
		showSeven()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-stairs" {
		showStairs()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-peel" {
		showPeel()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-half" {
		showHalf()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-lift" {
		showLift()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-approx" {
		showApprox()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-digits" {
		showDigits()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-five" {
		showFive()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-chain" {
		showChain()
		return
	}
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: columncheck [-chain|-five|-digits|-approx|-lift|-half|-peel|-stairs|-seven|-slope|-aux|-spacing|-depth|-strips|-turns|-frontier|-labels|-maxima]")
		os.Exit(2)
	}
	fmt.Println("k,columns,observations,private,shared,moduli,lower,constructed")
	for _, k := range lengths {
		for _, t := range shapes {
			p := design(k, t[0], t[1])
			fmt.Printf("%d,%d,%d,%d,%d,%v,%s,%s\n", p.k, p.n, p.m, p.d, p.s, p.mod, p.lower(), p.cost())
		}
	}
}
