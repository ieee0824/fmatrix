package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestRecenterTagArray(t *testing.T) {
	rng := rand.New(rand.NewPCG(607, 608))
	for n := 1; n <= 65; n++ {
		storage := make([]float32, reTinyWords(n)+2)
		if len(storage)-2 != (14*n+31)/32 {
			t.Fatal(n)
		}
		storage[0], storage[len(storage)-1] = 17, 19
		w := storage[1 : len(storage)-1]
		for i := range w {
			w[i] = math.Float32frombits(0xffffffff)
		}
		v := make([]uint16, n)
		for j := range n {
			v[j] = reTinyBad
		}
		for range 10 * n {
			j := rng.IntN(n)
			code := uint16(rng.IntN(1 << 14))
			reTinyWrite(w, j, code)
			v[j] = code
			for col, want := range v {
				if got := reTinyRead(w, col); got != want {
					t.Fatal(n, j, col, got, want)
				}
			}
		}
		if storage[0] != 17 || storage[len(storage)-1] != 19 {
			t.Fatal(n, "sentinel")
		}
	}
}

func TestRecenterTinyReject(t *testing.T) {
	v := reRule(rePart, false, false, false)
	for _, z := range []twistCode{{512, 0}, {0, -513}, {0, 0}} {
		_, tag := reTinyStep(z, reTinyInit, z != (twistCode{}), v)
		if tag != reTinyBad {
			t.Fatal(z)
		}
		_, tag = reTinyStep(twistCode{}, tag, true, v)
		if reTinyFinal(twistCode{}, tag, true, v)[0] >= 0 {
			t.Fatal("lost rejection")
		}
	}
}

type reExample struct{ positive, negative twistCode }

func reSign(z int32) int32 {
	if z < 0 {
		return -1
	}
	if z > 0 {
		return 1
	}
	return 0
}

// Construct literal ternary rows for all 25 possible shifts. The left
// row is all ones. Record positive and negative sums separately, so
// the subsequent test covers every order of additions in each section.
func reUnit(t *testing.T, a, b int32) (sum reExample) {
	t.Helper()
	y, v := 62*a+64*b, 66*a-64*b
	taken := [2]bool{}
	for j := range 260 {
		var x [5]int32
		if int32(j) < y*reSign(y) {
			x[3] = reSign(y)
		}
		if int32(j) < v*reSign(v) {
			x[4] = reSign(v)
		}
		z := twistEncode(x, false)
		for i, e := range [2]int32{a, b} {
			if !taken[i] && e*e == 4 && z[i]*reSign(e) > 0 {
				x[i] = -reSign(e)
				taken[i] = true
			}
		}
		for i, u := range twistEncode(x, false) {
			sum.positive[i] += max(0, u)
			sum.negative[i] += min(0, u)
		}
	}
	for i, e := range [2]int32{a, b} {
		s := sum.positive[i] + sum.negative[i]
		if e*e == 4 {
			if !taken[i] || s != e<<reShift-reSign(e) || sum.positive[i]-sum.negative[i] != 1<<24-1 {
				t.Fatal("large", a, b, i, s)
			}
		} else if s != e<<reShift || sum.positive[i]-sum.negative[i] > 4336*2048 {
			t.Fatal("small", a, b, i, s)
		}
	}
	return
}

// All 124^2 distinct answers can have exactly the same raw pair
// (-31,-31) immediately before the final all-zero section. The code
// must distinguish the answers without consulting an earlier input.
func TestRecenterSharpSpace(t *testing.T) {
	var unit [5][5]reExample
	for a := -2; a <= 2; a++ {
		for b := -2; b <= 2; b++ {
			unit[a+2][b+2] = reUnit(t, int32(a), int32(b))
		}
	}
	var seen [1 << 14]bool
	rule := reRule(rePart, false, false, false)
	count := 0
	for u := int32(-61); u <= 62; u++ {
		for v := int32(-61); v <= 62; v++ {
			remaining := twistCode{u, v}
			raw := twistCode{}
			tag := uint16(reTinyInit)
			for step := 1; step <= 31; step++ {
				a, b := max(-2, min(2, remaining[0])), max(-2, min(2, remaining[1]))
				c := unit[a+2][b+2]
				var full twistCode
				for j, e := range [2]int32{a, b} {
					remaining[j] -= e
					// Finish the two low digits with at most 61 further
					// trits per column, in rows 260..320 of the section.
					if step == 31 && e*e < 4 {
						d := -31 - raw[j]
						if d < -61 || d > 61 {
							t.Fatal("low correction")
						}
						c.positive[j] += max(0, d)
						c.negative[j] += min(0, d)
					}
					if c.positive[j]+max(0, raw[j]) >= 1<<24 || c.negative[j]+min(0, raw[j]) <= -1<<24 {
						t.Fatal("overflow", u, v, step, j)
					}
					full[j] = raw[j] + c.positive[j] + c.negative[j]
				}
				raw, tag = reTinyStep(full, tag, true, rule)
				if tag == reTinyBad {
					t.Fatal("rejected", u, v, step)
				}
			}
			if raw != (twistCode{-31, -31}) || remaining != (twistCode{}) || seen[tag] {
				t.Fatal(u, v, raw, tag)
			}
			seen[tag] = true
			got, ok := reTinyFinal(raw, tag, true, rule).decode(false)
			want := [5]int32{-31, -31, 0, 62*u + 64*v, 66*u - 64*v}
			if !ok || got != want {
				t.Fatal(u, v, got, want)
			}
			count++
		}
	}
	if count != 15376 || count <= 1<<13 || count >= 1<<14 {
		t.Fatal(count)
	}
}
