//go:build arm64 && !purego

package tritcarry

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestNinePackedBytes(t *testing.T) {
	const m, k = 54, 384
	rng := rand.New(rand.NewPCG(219, 518))
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8(rng.IntN(3) - 1)
	}
	ref := make([]int8, m/18*4*k)
	if !packNineGo(ref, a, m, k) {
		t.Fatal("reference")
	}
	for d := 0; d < 32; d++ {
		x := make([]int8, len(a)+d)
		copy(x[d:], a)
		output := make([]int8, len(ref)+33)
		for j := range output {
			output[j] = 120
		}
		body := output[32-d : len(output)-1-d]
		if !packNine(body, x[d:], m, k) || !slices.Equal(body, ref) || !slices.Equal(a, x[d:]) {
			t.Fatal("pack", d)
		}
		for j, v := range output {
			if (j < 32-d || j >= len(output)-1-d) && v != 120 {
				t.Fatal("write past buffer", d, j)
			}
		}
	}
}

func TestNineBadLanes(t *testing.T) {
	const m, k = 36, 128
	z, a := make([]int8, m/18*4*k), make([]int8, m*k)
	reject := func(pos int, v int8) {
		a[pos] = v
		if packNine(z, a, m, k) || a[pos] != v {
			t.Fatal(pos, v)
		}
		a[pos] = 0
	}
	for i := range a {
		reject(i, -128)
		reject(i, 2)
	}
	for v := -128; v <= 127; v++ {
		if v < -1 || v > 1 {
			for _, i := range []int{0, k - 1, 7*k + 8, 16 * k, 17*k + 15, 18 * k, len(a) - 1} {
				reject(i, int8(v))
			}
		}
	}
}
