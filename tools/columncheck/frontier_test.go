package main

import (
	"math"
	"math/big"
	"testing"
)

// Compare all four integrations with midpoint sums and check the
// stationary point, including the minimum at u=lambda.
func TestOneReadLimit(t *testing.T) {
	for _, f := range []float64{2, 2.125, 2.5, 3, 9} {
		for _, lambda := range []float64{0.0625, 0.25, 0.28, 0.5, 3} {
			u, phi := oneReadLimit(f, lambda)
			a := f - 1
			want := min(lambda, a*(1-math.Exp(-1/a)*(1+math.Sqrt(1-(1-1/a)*math.Exp(1/a)))))
			if math.Abs(u-want) > 1e-12 || u >= 1.0/3 || u <= 0 || u > lambda {
				t.Fatal(f, lambda, u, want)
			}
			const n = 20000
			s := (lambda - u) / a
			for i := range n {
				x := (float64(i) + 0.5) / n
				z := u * x
				s += (2*u*z/(f-2*z) + u*(1-2*u)/(f-2*u-(1-2*u)*x) + 2*u*z/(a-u+z)) / n
			}
			if math.Abs(s-phi) > 1e-9 {
				t.Fatal(f, lambda, u, s, phi)
			}
		}
	}
	for i, v := range []int{2, 2, 3} {
		a := new(big.Int).Lsh(big.NewInt(1), 96)
		b := new(big.Int).Add(new(big.Int).Lsh(a, 1), big.NewInt(int64(i)-1))
		if lowerCalls(new(big.Rat).SetFrac(b, a)) != v {
			t.Fatal(i)
		}
	}
}
