package main

import (
	"math"
	"math/big"
	"testing"
)

// Evaluate the reciprocal and multiplication error envelope as a
// rational inequality. The only floating point input is the actual
// binary32 reciprocal used by the decoder, represented exactly in Rat.
func TestWideCertificate(t *testing.T) {
	integer := func(x int) *big.Rat { return big.NewRat(int64(x), 1) }
	for _, d := range []digitLimits{widePair, wideTriples[0], wideTriples[1]} {
		digits := 3
		if d == widePair {
			digits = 2
		}
		z := d.maximum(digits)
		if z > 1<<24 || z < 1 {
			t.Fatal(d, z)
		}
		div, rest := 1, 0
		for j := 1; j < digits; j++ {
			rest += d.low * div
			div *= d.base
			if int(float32(div)) != div {
				t.Fatal(d, "divisor")
			}
			inv := float64(float32(1) / float32(div))
			u := new(big.Rat).SetFloat64(inv)
			// exp is the binary exponent of the next power of two.
			_, exp := math.Frexp(float64(z) * inv)
			if exp > 21 || exp < 1 || new(big.Rat).Mul(u, integer(z)).Cmp(integer(1<<exp)) >= 0 {
				t.Fatal(d, "magnitude")
			}
			delta := new(big.Rat).Mul(u, integer(div))
			delta.Abs(delta.Sub(delta, integer(1)))
			delta.Mul(delta, integer(z))
			delta.Add(delta, big.NewRat(int64(div), 1<<(25-exp)))
			margin := big.NewRat(int64(div-2*rest), 2)
			if delta.Cmp(margin) >= 0 {
				t.Fatal(d, j, delta, margin)
			}
			t.Logf("base=%d max=%d divisor=%d error<=%s margin=%s", d.base, z, div, delta.FloatString(12), margin)
		}
	}
}

func TestTightSpacingCanRoundWrong(t *testing.T) {
	// Independent rounding of the multiply is allowed. Use an explicit
	// conversion to require this path even on machines offering FMA.
	for _, c := range [][4]int{{321, -160, 159, 160}, {5791, -2895, 2895, 0}, {5792, 2895, 2895, 0}} {
		b := c[0]
		q := c[2] + b*c[3]
		z := c[1] + b*q
		const d = float32(1.5 * (1 << 23))
		inv := float32(1) / float32(b)
		got := int(float32(float32(float32(z)*inv)+d) - d)
		if got == q || int(float32(z)) != z {
			t.Fatal(c, z, got, q)
		}
		t.Logf("base=%d z=%d quotient=%d rounded=%d", b, z, q, got)
	}
}

func TestWideInformationLimit(t *testing.T) {
	const states = 1<<25 + 1
	for _, p := range [][2]int{{2, 2895}, {3, 160}, {4, 37}, {5, 15}, {6, 8}} {
		count := func(k int) int {
			x := 1
			for range p[0] {
				x *= 2*k + 1
			}
			return x
		}
		if count(p[1]) > states || count(p[1]+1) <= states {
			t.Fatal(p)
		}
	}
}
