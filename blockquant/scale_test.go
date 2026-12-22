package blockquant

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Enumerate all 8^n magnitude assignments independently of the scale
// sweep, including the assignments that never occur under rounding.
func bruteScale(x []float32) float64 {
	best := math.Inf(1)
	for mask := 0; mask < 1<<(3*len(x)); mask++ {
		var p, q float64
		for i, v := range x {
			d := float64(mask >> (3 * i) & 7)
			p += math.Abs(float64(v)) * d
			q += d * d
		}
		if q == 0 {
			continue
		}
		s := float64(float32(p / q))
		var sum float64
		for i, v := range x {
			d := math.Abs(float64(v)) - float64(mask>>(3*i)&7)*s
			sum += d * d
		}
		best = min(best, sum)
	}
	return best
}

func TestSweepAllDigits(t *testing.T) {
	rng := rand.New(rand.NewPCG(7517, 6034))
	cases := [][]float32{{0}, {-1, 1, 0}, {1, 3, 5, 7}, {13, -11, 7, -9, 1}, {12, 12, 7, 7, 9}, {7, 2.5, 3.5, -4.5}, {127, 1, 2, 3, 4}, {1e-29, -3e-29, 1e-30}, {math.MaxFloat32, -1e36, 3e37}, {math.SmallestNonzeroFloat32}}
	for i := range 60 {
		x := make([]float32, 1+i%5)
		for j := range x {
			if i%3 == 0 {
				x[j] = float32(rng.IntN(16) - 8)
			} else {
				x[j] = float32(rng.NormFloat64())
			}
		}
		cases = append(cases, x)
	}
	for _, x := range cases {
		want := bruteScale(x)
		for _, fit := range []Fit{LeastSquares, Chord} {
			s, got := fitScale(x, fit, make([]float32, len(x)))
			if math.Abs(got-want) > 1e-12*want || math.IsNaN(got) {
				t.Fatal("nearest FP32 scale", fit, x, s, got, want)
			}
		}
	}
}

func TestResidualComparison(t *testing.T) {
	rng := rand.New(rand.NewPCG(1241, 685))
	for k := 1; k <= 4096; k *= 2 {
		for trial := range 4 {
			x := make([]float32, k)
			for i := range x {
				x[i] = float32(rng.NormFloat64())
				if trial%2 == 0 {
					x[i] = float32(math.Round(float64(x[i])))
				}
				if trial >= 2 {
					x[0] = 30
				}
			}
			_, peak := fitScale(x, MaxAbs, nil)
			_, best := fitScale(x, LeastSquares, make([]float32, k))
			if best > peak*(1+1e-14) {
				t.Fatal("fit got worse", k, peak, best)
			}
		}
	}
}
