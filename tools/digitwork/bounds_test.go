package digitwork

import (
	"math"
	"testing"
)

// Failure to pack a triple and ambiguity after packing are separate events.
// Accumulate small upper tails directly instead of subtracting them from 1.
func TestDecode257Expected(t *testing.T) {
	const k, r, n = 288, 128, 384
	weights := mixedWeights(k)
	var failLow, failHigh, ask float64
	x, y := make([]float64, 2*k+3), make([]float64, 2*k+3)
	x[k+1] = 1
	for w, p := range weights {
		if w > 256 {
			failLow += p
		}
		if w > 253 {
			failHigh += p
		}
		if w <= 256 {
			// Conditional on w nonzeros, the true digit is a sum of w
			// independent uniform trits.
			for j := -w; j <= w; j++ {
				if decode257Abs(j)+w >= 257 {
					ask += p * x[k+1+j]
				}
			}
		}
		if w == k {
			break
		}
		for j := k - w; j <= k+2+w; j++ {
			y[j] = (x[j-1] + x[j] + x[j+1]) / 3
		}
		x, y = y, x
	}
	good := 1 - failLow
	badGroups := r * (failLow + good*failLow + good*good*failHigh)
	queries := 2 * r * n * good * (1 - failHigh) * ask
	if math.Abs(badGroups-3.743e-15) > 1e-18 || math.Abs(queries-0.5404) > 0.0001 {
		t.Fatal(badGroups, queries)
	}
	t.Logf("E[split]=%.12g E[parity]=%.12g E[MAC]=%.12g", badGroups, queries, (r+badGroups)*k*n)
}

func TestMixedAndStrassenChecks(t *testing.T) {
	// The first low correction changes the next centered digit.
	const z = 129 + 257*128
	if decoded := decode257Fast(z); decoded != [3]int{-128, -128, 1} {
		t.Fatal(decoded)
	}
	var cost decode257Cost
	if got := decode257One(z, [3]int{129, 128, 0}, [2][]uint64{{1}, {0}}, []uint64{1}, &cost); got != [3]int{129, 128, 0} {
		t.Fatal(got)
	}

	// Check the numerical upper bound for the depth-four low-digit repair.
	const k = 1024
	q := math.Sqrt(5.0 / 2)
	bound := k * k * q * math.Pow((2+2*math.Sqrt(10))/9, k)
	if bound <= 3.34e-29 || bound >= 3.35e-29 {
		t.Fatal(bound)
	}
	// Compare with the exact event bound via a distribution recurrence.
	prob := make([]float64, 2*k+1)
	prob[0] = 1
	for i := 1; i <= k; i++ {
		for j := 2 * i; j >= 0; j-- {
			x := 5 * prob[j]
			if j >= 1 {
				x += 2 * prob[j-1]
			}
			if j >= 2 {
				x += 2 * prob[j-2]
			}
			prob[j] = x / 9
		}
	}
	tail := 0.0
	for _, p := range prob[k-1:] {
		tail += p
	}
	if tail <= 0 || k*k*tail > bound {
		t.Fatal(tail, bound)
	}
	t.Logf("E[repaired] <= %.12g by recurrence, <= %.12g by Markov", k*k*tail, bound)
}
