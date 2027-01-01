package main

import (
	"fmt"
	"math"
	"math/big"
)

// The five true coordinates are w, x, u, y and v, in that order.
// Projecting along (b,A) cancels u and retains two radix-Q digits.
type halfPlan struct {
	j, q, p, a, b, l *big.Int
	columns          [][]*big.Int
}

func halfCandidate(j, p *big.Int) *halfPlan {
	if j.Sign() <= 0 || p.Sign() <= 0 || p.Bit(0) == 0 {
		panic("half parameters")
	}
	q := lplus(ltimes(j, j), lplus(j, num(1)))
	a := lplus(ltimes(num(2), j), num(1))
	b := lquo(lminus(ltimes(p, a), num(1)), num(2))
	q2 := power(q, 2)
	C := lquo(lminus(ltimes(new(big.Int).Mod(a, num(4)), a), num(9)), num(4))
	D := lquo(lminus(ltimes(num(2), q2), ltimes(b, C)), a)
	F := centered(ltimes(ltimes(p, p), q2), b)
	E := lquo(lminus(ltimes(p, q2), ltimes(a, F)), b)
	l := lquo(lminus(ltimes(p, D), ltimes(num(2), F)), b)
	cols := [][]*big.Int{
		{num(2), new(big.Int).Neg(p)},
		{num(-3), lquo(lplus(a, ltimes(num(3), p)), num(2))},
		{new(big.Int).Neg(a), b},
		{E, F}, {C, D},
	}
	row := []*big.Int{b, a}
	for i, target := range []*big.Int{num(-1), ltimes(num(2), q), num(0), ltimes(p, q2), ltimes(num(2), q2)} {
		if ldot(row, cols[i]).Cmp(target) != 0 {
			panic("half projection")
		}
	}
	if lminus(ltimes(E, D), ltimes(C, F)).Cmp(ltimes(q2, l)) != 0 {
		panic("half determinant")
	}
	return &halfPlan{j, q, p, a, b, l, cols}
}

func (v *halfPlan) valid() bool { return v.l.Cmp(v.q) >= 0 }
func (v *halfPlan) cost() *big.Int {
	return (&liftPlan{m: 2, columns: v.columns}).cost()
}
func (v *halfPlan) encode(x []*big.Int) []*big.Int {
	return (&liftPlan{m: 2, columns: v.columns}).encode(x)
}
func (v *halfPlan) decode(z []*big.Int) []*big.Int {
	if !v.valid() {
		panic("insufficient high-digit spacing")
	}
	q := v.q
	value := lplus(ltimes(v.b, z[0]), ltimes(v.a, z[1]))
	w := centered(new(big.Int).Neg(value), q)
	half := lquo(lplus(q, num(1)), num(2))
	f := lquo(lplus(value, w), q)
	x := centered(ltimes(half, f), q)
	h := lquo(lminus(f, ltimes(num(2), x)), q)
	y0 := new(big.Int).Mod(h, num(2))
	v0 := lquo(lminus(h, ltimes(v.p, y0)), num(2))
	residual := new(big.Int).Set(z[1])
	for j, amount := range []*big.Int{w, x, nil, y0, v0} {
		if amount != nil {
			residual.Sub(residual, ltimes(v.columns[j][1], amount))
		}
	}
	uMinusLD := lquo(residual, v.b)
	u := centered(uMinusLD, v.l)
	d := lquo(lminus(u, uMinusLD), v.l)
	return []*big.Int{w, x, u, lplus(y0, ltimes(num(2), d)), lminus(v0, ltimes(v.p, d))}
}

func (v *halfPlan) excess() float64 {
	// Use rational subtraction to avoid losing the whole gap at
	// large widths. None of these estimates enter the decoder.
	leading := new(big.Rat).Mul(lreal(v.q), lroot(v.q, 1, 2))
	num := new(big.Rat).Sub(lreal(v.cost()), leading)
	value, _ := num.Quo(num, lroot(v.q, 3, 4)).Float64()
	return value
}

// The asymptotic construction chooses p in a short interval in one
// residue class. For each finite j check l >= q exactly, too.
func halfSample(j *big.Int) *halfPlan {
	width := lplus(power(j, 2), lplus(j, num(1)))
	n, _ := lroot(width, 1, 4).Float64()
	target := math.Sqrt(2./3) * n
	lo, hi := target-4*math.Sqrt(n), target-math.Sqrt(n)
	var best *halfPlan
	for p := 1 + 8*int(math.Ceil((lo-1)/8)); float64(p) <= hi; p += 8 {
		v := halfCandidate(j, num(p))
		if v.valid() && (best == nil || v.columns[3][1].CmpAbs(best.columns[3][1]) < 0) {
			best = v
		}
	}
	if best == nil {
		panic("no admissible sample")
	}
	return best
}

func halfExamples() []*halfPlan {
	cases := [][2]int{{2, 1}, {25, 3}, {77, 7}, {89, 7}, {99, 9}, {111, 9}, {125, 9}}
	var out []*halfPlan
	for _, v := range cases {
		out = append(out, halfCandidate(num(v[0]), num(v[1])))
	}
	for e := 16; e <= 48; e += 4 {
		for residue := range 2 {
			j := lplus(new(big.Int).Lsh(num(1), uint(e)), num(residue))
			out = append(out, halfSample(j))
		}
	}
	return out
}
func showHalf() {
	fmt.Println("j,q,p,A,b,E,F,C,D,L,price,scaled_gap")
	for _, v := range halfExamples() {
		if !v.valid() {
			panic("inadmissible half example")
		}
		c := v.columns
		fmt.Printf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%.9g\n", v.j, v.q, v.p, v.a, v.b, c[3][0], c[3][1], c[4][0], c[4][1], v.l, v.cost(), v.excess())
	}
}
