package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestDuetRules(t *testing.T) {
	for k := 1; k <= 4096; k++ {
		v := duetChoice(k)
		if v.g < 32 || v.g > 91 || v.q < 2*k+6 || v.g*(v.g+1) < 2*k+6 || v.q%2 != 0 {
			t.Fatal(k, v)
		}
		if (2*v.g+1)*((1<<24)/v.q+2) >= 1<<24 || 1+v.q*(v.g+2) >= 1<<24 {
			t.Fatal("bound", k, v)
		}
	}
	for k := 1; k <= 4; k++ {
		r := duetRule{q: 2*k + 1, g: 1}
		for r.g*(r.g+1) < r.q {
			r.g++
		}
		q := r.q
		for key := range q * q * q * q * q {
			var x [5]int
			data := key
			for i := range x {
				x[i] = data%q - k
				data /= q
			}
			a, b := r.encode(x)
			if got := r.decode(a, b); got != x {
				t.Fatal(k, x, got)
			}
		}
	}
}

func TestDuetLookup(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152, 1536, 2048, 4096} {
		tab := duetLookup(k)
		for key := range 243 {
			item := key
			var x [5]int
			for i := range x {
				x[i] = item%3 - 1
				item /= 3
			}
			a, b := tab.values[key][0]*scaledBack, tab.values[key][1]*scaledBack
			if got := tab.rule.decode(int(a), int(b)); got != x {
				t.Fatal(k, x, got)
			}
		}
	}
}

// Check separately rounded products as well as fused operations.
// For a finite raw observation we can recover all five true outputs.
func (r duetRule) model(a, b float32, fused bool) (z [5]float32) {
	fma := func(a, b, c float32) float32 {
		if fused {
			return float32(math.FMA(float64(a), float64(b), float64(c)))
		}
		prod := float32(a * b)
		return prod + c
	}
	const bias = 1.5 * (1 << 23)
	q, g, h := float32(r.q), float32(r.g), float32(r.g*(r.g+1))
	p := fma(a, scaledBack/q, bias) - bias
	s := fma(b, scaledBack/q, bias) - bias
	e := fma(s-p, -g, p)
	d := fma(e, 1/h, bias) - bias
	z[4] = fma(d, -h, e)
	z[0], z[2] = fma(p, -q, a*scaledBack), fma(s, -q, b*scaledBack)
	z[3] = fma(g, d, s-p)
	z[1] = z[3] + d
	return
}

func TestDuetFusedAndRounded(t *testing.T) {
	rng := rand.New(rand.NewPCG(38108, 214))
	for _, k := range []int{512, 768, 1024, 1152, 1536, 2048, 4096} {
		r := duetChoice(k)
		finite, broken := 0, 0
		for i := range 100243 {
			var x [5]int
			key := i
			for j := range x {
				if i < 243 {
					x[j] = (key%3 - 1) * k
					key /= 3
				} else {
					x[j] = rng.IntN(2*k+1) - k
				}
			}
			if i >= 243 && i%2 == 0 {
				// Probe near the finite threshold in the two high digits.
				for _, j := range []int{1, 3} {
					limit := ((1<<24)/r.q - x[4]) / (r.g + j/2)
					sign := 1
					if rng.IntN(2) == 0 {
						sign = -1
					}
					x[j] = sign * min(k, max(-k, limit+rng.IntN(7)-3))
				}
			}
			a, b := r.encode(x)
			ok := max(oddAbs(a), oddAbs(b)) < 1<<24
			if ok {
				finite++
			} else {
				broken++
			}
			if u := r.decode(a, b); u != x {
				t.Fatal(k, x, u)
			}
			for _, fused := range []bool{false, true} {
				got := r.model(float32(a)*scaledUnit, float32(b)*scaledUnit, fused)
				if scaledFinite(got[4]) != ok {
					t.Fatal(k, a, b, fused, got)
				}
				if ok {
					for j, w := range x {
						if got[j] != float32(w) {
							t.Fatal(k, x, a, b, fused, got)
						}
					}
				}
			}
		}
		if min(finite, broken) == 0 {
			t.Fatal(k, finite, broken)
		}
		t.Log(k, finite, broken)
	}
}
