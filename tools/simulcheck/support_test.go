package main

import (
	"math"
	"math/big"
	"testing"
)

// One product pair A*B, U*V. All four matrices are independent.
// The number of nonzero entries in each line is Binomial(k,2/3).
// If both left matrices OR both right matrices have maximum <=127,
// the guard passes. At least one of A or B must meet that bound.
func supportBounds(k, m, n int) (lower, upper float64) {
	row, den, term := new(big.Int), new(big.Int), new(big.Int)
	for i := 0; i <= k; i++ {
		term.Binomial(int64(k), int64(i))
		term.Lsh(term, uint(i))
		den.Add(den, term)
		if i <= 127 {
			row.Add(row, term)
		}
	}
	p, _ := new(big.Rat).SetFrac(row, den).Float64()
	r, c := math.Pow(p, float64(m)), math.Pow(p, float64(n))
	return r*r + c*c - r*r*c*c, r + c - r*c
}

func TestSupportBounds(t *testing.T) {
	for _, k := range []int{96, 128, 144, 160, 164, 168, 172, 176, 192} {
		lo, hi := supportBounds(k, 128, 128)
		t.Logf("K=%d [%.10g,%.10g]", k, lo, hi)
		if lo <= 0 || lo > hi || hi > 1 || k == 160 && lo < 0.9987 || k == 192 && hi >= 7.43e-43 {
			t.Fatal(k, lo, hi)
		}
	}
}

// q is the probability of 128 or more successes among k independent
// positions, each with probability num/denom. Count even the rare tail
// via positive terms, avoiding subtraction near one.
func upperTail(k int, num, denom int64) float64 {
	n, d := new(big.Int), new(big.Int)
	for i := 128; i <= k; i++ {
		b := new(big.Int).Binomial(int64(k), int64(i))
		b.Mul(b, new(big.Int).Exp(big.NewInt(num), big.NewInt(int64(i)), nil))
		b.Mul(b, new(big.Int).Exp(big.NewInt(denom-num), big.NewInt(int64(k-i)), nil))
		n.Add(n, b)
	}
	d.Exp(big.NewInt(denom), big.NewInt(int64(k)), nil)
	p, _ := new(big.Rat).SetFrac(n, d).Float64()
	return p
}

func TestOverlapCost(t *testing.T) {
	const entries = 4 * 128 * 128
	for _, k := range []int{160, 168, 176, 184, 192} {
		p := upperTail(k, 2, 3)
		cost := entries * p * p
		reject := entries * upperTail(k, 4, 9)
		if reject <= 0 || reject > 0.00003 || k == 176 && (cost < 165 || cost > 166) {
			t.Fatal(k, cost, reject)
		}
		t.Logf("K=%d expected checks <= %.10g, uncapped rejection <= %.10g", k, cost, reject)
	}
}
