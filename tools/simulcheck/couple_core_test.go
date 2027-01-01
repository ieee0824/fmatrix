package main

import (
	"math/rand/v2"
	"testing"
)

func TestCoupleRecovery(t *testing.T) {
	rng := rand.New(rand.NewPCG(600, 204))
	var total, valid, known, ambiguous int
	for _, k := range []int{384, 512, 640, 768, 1024} {
		for _, extra := range []bool{false, true} {
			v := coupleChoice(k, extra)
			d := v.b / v.t
			if v.a != v.t*v.b || d*v.m != v.a || v.b%v.t != 0 {
				t.Fatal(v)
			}
			for trial := range 20000 {
				var target [6]int
				wx, wy := rng.IntN(v.a), rng.IntN(v.a)
				for i := range target {
					m := wx
					if i >= 3 {
						m = wy
					}
					if trial%4 == 0 {
						m = min(m, 12)
					}
					target[i] = rng.IntN(2*m+1) - m
				}
				a, b := v.words(target)
				if max(oddAbs(a), oddAbs(b)) >= 1<<24 {
					continue
				}
				x := v.guess(a, b)
				ra, rb := v.words(x)
				if ra != a || rb != b {
					t.Fatal("identity", v, a, b, x, ra, rb)
				}
				total++
				if !v.certify(x, wx, wy, false) {
					continue
				}
				valid++
				if x[0] != target[0] || (x[3]-target[3])%d != 0 || oddAbs(x[3]-target[3]) >= v.a {
					t.Fatal("residue", v, x, target)
				}
				if v.t == 1 || x[3] == target[3] {
					known++
					if x != target {
						t.Fatal("decoded", v, x, target)
					}
				} else {
					ambiguous++
				}
			}
		}
	}
	if valid == 0 || known == 0 || ambiguous == 0 {
		t.Fatal(total, valid, known, ambiguous)
	}
	t.Log(total, valid, known, ambiguous)
}

func TestCoupleBoundaries(t *testing.T) {
	// The strict inequality on the upper left digit matters. Shifts
	// in y0, y1 and x2 can
	// preserve both observations when d=b and no check is applied.
	v := coupleChoice(512, false)
	x, y := [6]int{0, 0, 0, 224, 0, 0}, [6]int{0, 0, -1, -224, 1, 0}
	a, b := v.words(x)
	c, d := v.words(y)
	if a != c || b != d || v.certify(x, 1, 224, false) {
		t.Fatal(x, y, a, b, c, d)
	}
	// Intermediate values of the check must be exact even when the
	// last digit would put the full number outside the FP32 range.
	for _, k := range []int{384, 512, 640, 768, 1024} {
		for _, extra := range []bool{false, true} {
			v := coupleChoice(k, extra)
			m := 0
			for i := 0; i < v.g; i++ {
				if m >= 1<<24 {
					t.Fatal("check prefix", v, m)
				}
				m = m*v.m + v.a - 1
			}
		}
	}
}
