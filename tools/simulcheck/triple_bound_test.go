package main

import (
	"math"
	"math/big"
	"testing"
)

// A row is either short enough for a lower digit, usable only at
// the top, or too long for all three. Counts are exact before forming
// probabilities. Use positive terms for the capacity distribution.
func tripleChance(k, m, cutoff int) (fixed, moved float64) {
	var small, top, term, den big.Int
	for j := 0; j <= k; j++ {
		term.Binomial(int64(k), int64(j))
		term.Lsh(&term, uint(j))
		den.Add(&den, &term)
		if j <= cutoff {
			small.Add(&small, &term)
		} else if j <= 255 {
			top.Add(&top, &term)
		}
	}
	p, _ := new(big.Rat).SetFrac(&small, &den).Float64()
	q, _ := new(big.Rat).SetFrac(&top, &den).Float64()
	comp := (m + 2) / 3
	lo := min(m, 2*comp)
	fixed = math.Pow(p, float64(lo)) * math.Pow(p+q, float64(m-lo))
	dp := make([]float64, comp+1)
	dp[0] = 1
	for i := 0; i < m; i++ {
		for j := comp; j >= 1; j-- {
			dp[j] = dp[j]*p + dp[j-1]*q
		}
		dp[0] *= p
	}
	for _, num := range dp {
		moved += num
	}
	return fixed, moved
}

func TestTripleChance(t *testing.T) {
	const m = 384
	// For every original entry of the answer the summands -1,0,1
	// have weights 2,5,2. Take the union over all entries BEFORE
	// decisions depending on support or row order.
	mass := []float64{1}
	for k := 1; k <= 320; k++ {
		next := make([]float64, len(mass)+2)
		for j, v := range mass {
			next[j] += v * 2 / 9
			next[j+1] += v * 5 / 9
			next[j+2] += v * 2 / 9
		}
		mass = next
		switch k {
		case 128, 176, 192, 256, 272, 280, 288, 320:
		default:
			continue
		}
		tail := 0.0
		for j, v := range mass {
			if j-k < -64 || j-k >= 64 {
				tail += v
			}
		}
		a, b := tripleChance(k, m, 127)
		c, d := tripleChance(k, m, 191)
		if a > b+1e-12 || c > d+1e-12 || b > d+1e-12 || d > 1+1e-12 || tail <= 0 {
			t.Fatal(k, a, b, c, d, tail)
		}
		if k == 272 && (d < 0.999 || c > 0.000001 || m*m*tail >= 0.002) {
			t.Fatal(k, c, d, tail)
		}
		t.Logf("K=%d direct fixed %.9g moved %.9g; eligible fixed %.9g moved %.9g; repair union %.9g", k, a, b, c, d, m*m*tail)
	}
}
