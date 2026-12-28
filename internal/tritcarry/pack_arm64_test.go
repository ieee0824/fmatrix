//go:build !purego

package tritcarry

import (
	"slices"
	"testing"
)

func TestPackCarryNEON(t *testing.T) {
	const m, k = 20, 256
	src, want := carryPanel(m, k)
	for offset := 1; offset <= 16; offset++ {
		a, z := make([]int8, len(src)+offset), make([]int8, len(want)+offset+1)
		copy(a[offset:], src)
		z[offset-1], z[len(z)-1] = 88, -79
		body := z[offset : len(z)-1]
		used, ok := packBlocks(body, a[offset:], m, k)
		if !used || !ok || !slices.Equal(body, want) || !slices.Equal(a[offset:], src) ||
			z[offset-1] != 88 || z[len(z)-1] != -79 {
			t.Fatal("offset", offset)
		}
	}
	z := make([]int8, len(want))
	if testing.AllocsPerRun(3, func() {
		if used, ok := packBlocks(z, src, m, k); !used || !ok {
			panic("pack")
		}
	}) != 0 {
		t.Fatal("heap allocation")
	}
}

func TestPackCarryBadBytes(t *testing.T) {
	const m, k = 20, 128
	a, want := carryPanel(m, k)
	out := make([]int8, len(want))
	check := func(i int, bad int8) {
		save := a[i]
		a[i] = bad
		if used, ok := packBlocks(out, a, m, k); !used || ok || a[i] != bad {
			t.Fatal(i, bad)
		}
		a[i] = save
	}
	// Every lane in each load, both ends of the input and the second strip.
	for i := range a {
		check(i, -128)
		check(i, 2)
	}
	// Every invalid value, including values aliased by byte multiplication.
	for x := -128; x <= 127; x++ {
		if x >= -1 && x <= 1 {
			continue
		}
		for _, pos := range []int{0, 1, 15, 16, 31, len(a) / 2, len(a) - 1} {
			check(pos, int8(x))
		}
	}
	if used, ok := packBlocks(out, a, m, k); !used || !ok || !slices.Equal(out, want) {
		t.Fatal("validation state leaked across calls")
	}
}
