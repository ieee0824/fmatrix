//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

// Direct alternating sums on original cells, deliberately independent
// of the packed parity difference and the lower-bound implementation.
func TestDualRectangles(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 642))
	for _, k := range []int{1, 9, 63, 64, 65, 120, 128} {
		for _, m := range []int{3, 17, 127, 256, 311} {
			x := make([]int8, m*k)
			for i := range x {
				x[i] = int8(rng.IntN(2))
			}
			diff := horizontalDiff(x, m, k)
			for q := 2; q < m; q++ {
				exact, odd := 0, 0
				for i := 0; i < m; i += 2 * q {
					for j := 0; j+1 < q && i+j+q+1 < m; j += 2 {
						for l := range k {
							a := (i+j)*k + l
							b := a + q*k
							d := int(x[a] - x[a+k] - x[b] + x[b+k])
							exact += max(d, -d)
							odd += d & 1
						}
					}
				}
				v := rectangleFloor(diff, q, m*k+1)
				if v != odd || v > exact {
					t.Fatal("parity", m, k, q, v, exact, odd)
				}
				if w := rectangleFloor(diff, q, 10); w > v || w < min(v, 10) {
					t.Fatal("stop", m, k, q, w, v)
				}
			}
		}
	}
}

func TestGuardedInsideFallback(t *testing.T) {
	x := []int8{0, 1, 1, 0}
	a, e := PackInside(x, 2, 2, InsideRows)
	b, f := PackLeftGuarded(x, 2, 2, AxisMin)
	if e != nil || f != nil || a.Encoded() || !reflect.DeepEqual(a, b) {
		t.Fatal("left-r fallback", a, b, e, f)
	}
}

func TestDualRejection(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 272))
	n := 0
	for _, m := range []int{256, 457, 1024, 3073, 4096, 8192, 65535} {
		k := 11
		if m >= 3073 {
			k = 128
		}
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(rng.IntN(2))
		}
		b, d, _ := axisInput(x, m, k, 3)
		if d >= 0 {
			t.Fatal("variable fixture")
		}
		u := dualSearch{raggedBuilder: newRagged(b), x: x}
		limit := (m + 2048) * ((k + 7) / 8)
		words, rect := u.dualReject(limit, 9), u.rectangleReject(limit, 9)
		t.Log(m, "word", words, "rectangles", rect)
		if m == 3073 || m == 4096 {
			if !rect {
				t.Fatal("rectangle witness", m)
			}
		}
		if m >= 8192 && !words {
			t.Fatal("word witness", m)
		}
		if m > 1024 {
			continue
		}
		for _, single := range []bool{false, true} {
			a, e := PackGuarded(x, m, k, single, GuardNeither)
			if e != nil {
				t.Fatal(e)
			}
			for _, g := range []DualGuard{GuardWords, GuardRectangles, GuardBoth} {
				w, e := PackGuarded(x, m, k, single, g)
				if e != nil || !reflect.DeepEqual(a, w) {
					t.Fatal("guard changed bytes", m, single, g, e)
				}
				n++
			}
		}
	}
	if _, err := PackGuarded([]int8{0}, 1, 1, true, 4); err != ErrShape {
		t.Fatal("guard shape")
	}
	t.Log("matched", n)
}

// Compare all ablations before timing. Skip when the fixtures are absent.
// Profiles are loaded by the optional test in dual_oracle_test.go.
func checkGuardBytes(t *testing.T, x []int8, m, k int) {
	t.Helper()
	for _, single := range []bool{true, false} {
		var original *RaggedPlan
		var err error
		if single {
			original, err = PackRagged(x, m, k, AxisMin)
		} else {
			original, err = PackGuarded(x, m, k, false, GuardNeither)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, guard := range []DualGuard{GuardNeither, GuardWords, GuardRectangles, GuardBoth} {
			p, err := PackGuarded(x, m, k, single, guard)
			if err != nil || !reflect.DeepEqual(original, p) {
				t.Fatal("guard bytes", m, k, single, guard, err)
			}
		}
	}
	a, e := PackInside(x, m, k, InsideRows)
	b, f := PackLeftGuarded(x, m, k, AxisMin)
	if e != nil || f != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("left-r", m, k, e, f)
	}
	c, e := PackRagged(x, m, k, AxisWork)
	d, f := PackRaggedGuarded(x, m, k, AxisWork)
	if e != nil || f != nil || !reflect.DeepEqual(c, d) {
		t.Fatal("ragged-work", m, k, e, f)
	}
}
