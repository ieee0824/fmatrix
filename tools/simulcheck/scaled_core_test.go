package main

import (
	"math"
	"os"
	"testing"
)

// A sum outside the finite range can cancel in real arithmetic. In
// binary32 the intermediate failure must not turn into a finite value.
func TestScaledLostUnit(t *testing.T) {
	first := float32(1<<24 - 1)
	sum := func(a, b float32) float32 { return float32(a + b) }
	if got := sum(sum(first, 2), -first); got != 1 {
		t.Fatal(got)
	}
	x := first * scaledUnit
	if x != math.MaxFloat32 || !scaledFinite(x) {
		t.Fatal(x)
	}
	for _, sign := range []float32{-1, 1} {
		huge := sum(sign*x, sign*scaledUnit)
		if scaledFinite(huge) || scaledFinite(sum(huge, -sign*x)) || scaledFinite(huge-huge) {
			t.Fatal(huge)
		}
	}
}

// Every admissible signed zero ambiguity is a collision between two
// nonnegative tuples. This test does not trust the modular proof.
func TestScaledInjection(t *testing.T) {
	for _, k := range []int{512, 768, 1152} {
		for _, stress := range []bool{false, true} {
			v := scaledChoice(k, stress)
			if !v.valid() {
				t.Fatal(v)
			}
			l, h := v.limits()
			sum := 0
			for _, w := range v.weights[:v.g] {
				sum += w
			}
			span := 1 + sum*(v.p-1+v.c*(v.q-1))
			// Check all positions in the nonnegative box, not all
			// integers in its enclosing interval.
			seen := make([]uint64, (span+63)/64)
			count := 0
			var visit func(int, int)
			visit = func(i, s int) {
				if i == v.g {
					bit := uint64(1) << (s % 64)
					if seen[s/64]&bit != 0 {
						t.Fatal(v, s)
					}
					seen[s/64] |= bit
					count++
					return
				}
				for x := range v.p {
					for y := range v.q {
						visit(i+1, s+v.weights[i]*(x+v.c*y))
					}
				}
			}
			visit(0, 0)
			expected := 1
			for range v.g {
				expected *= v.p * v.q
			}
			if count != expected {
				t.Fatal(count, expected)
			}
			t.Log(k, v.b, v.c, count, span, sum, l, h)
		}
	}
}

func TestScaledResiduals(t *testing.T) {
	const top = 1<<24 - 1
	const bias float32 = 1.5 * (1 << 23)
	step := 403
	if os.Getenv("FMATRIX_CHECK_SCALED_ALL") == "1" {
		step = 1
	}
	for _, k := range []int{512, 768, 1152} {
		for _, stress := range []bool{false, true} {
			v := scaledChoice(k, stress)
			b, c := float32(v.b), float32(v.c)
			low, mid := (middleStep{b: v.b, c: v.c}).bounds()
			check := func(z int) {
				x := float32(z) * scaledUnit
				if !scaledFinite(x) || int(x*scaledBack) != z {
					t.Fatal(z, x)
				}
				p := x*(scaledBack/b) + bias - bias
				q := x*(scaledBack/(b*c)) + bias - bias
				r, s := x*scaledBack-b*p, p-c*q
				if oddAbs(int(r)) > low || oddAbs(int(s)) > mid || int(r)+v.b*(int(s)+v.c*int(q)) != z {
					t.Fatal(v, z, p, q, r, s)
				}
			}
			for z := -top; z <= top; z += step {
				check(z)
			}
			for z := top - 1024; z <= top; z++ {
				check(z)
				check(-z)
			}
		}
	}
}
