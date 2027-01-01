package main

import (
	"math/big"
	"testing"
)

// For an independent uniform ternary pair, count 2*a*v+u*b exactly.
// Then convolve the 7 counts along K. No normal-tail approximation.
// These are unconditional bounds. An implementation may skip the test
// or fall back before decoding, so it can only repair fewer entries.
func TestUniformTail(t *testing.T) {
	var weights [7]int64
	for i := range 81 {
		a, u, b, v := i%3-1, (i/3)%3-1, (i/9)%3-1, i/27-1
		weights[3+2*a*v+u*b]++
	}
	if weights != [7]int64{4, 10, 14, 25, 14, 10, 4} {
		t.Fatal(weights)
	}
	dp := make([]big.Int, 1)
	dp[0].SetInt64(1)
	var term, total, flagged, wrapped big.Int
	for k := 1; k <= 128; k++ {
		next := make([]big.Int, len(dp)+6)
		for j := range dp {
			for h, w := range weights {
				term.Mul(&dp[j], big.NewInt(w))
				next[j+h].Add(&next[j+h], &term)
			}
		}
		dp = next
		if k != 96 && k != 128 {
			continue
		}
		total.SetInt64(0)
		flagged.SetInt64(0)
		wrapped.SetInt64(0)
		for j := range dp {
			m := j - 3*k
			total.Add(&total, &dp[j])
			if m >= 128 || m < -128 {
				flagged.Add(&flagged, &dp[j])
			}
			if m >= 256 || m < -256 {
				wrapped.Add(&wrapped, &dp[j])
			}
		}
		if total.Cmp(new(big.Int).Exp(big.NewInt(81), big.NewInt(int64(k)), nil)) != 0 {
			t.Fatal("mass", k)
		}
		ratio := func(a *big.Int) float64 {
			v, _ := new(big.Rat).SetFrac(a, &total).Float64()
			return v
		}
		f, w := ratio(&flagged), ratio(&wrapped)
		if f <= w || w <= 0 || (k == 96 && f >= 4.781e-19) || (k == 128 && f >= 1.866e-14) {
			t.Fatal(k, f, w)
		}
		t.Logf("K=%d candidate <= %.10g, cross outside [-256,255] %.10g, expected candidates per 12 pairs <= %.10g", k, f, w, 12*float64(k*k)*f)
	}
}
