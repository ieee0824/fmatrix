package tritcarry

import (
	"slices"
	"testing"
)

func checkWidePrefix(t *testing.T, dst, a []int8, m, k int) {
	t.Helper()
	for _, last := range []int{87, 84} {
		checkWideWeight(t, dst, a, m, k, last)
	}
}

func checkWideWeight(t *testing.T, dst, a []int8, m, k, last int) {
	t.Helper()
	neon, ref, code := packFiveBlocks, packFiveGo, Half87
	if last == 84 {
		neon, ref, code = packShortBlocks, packShortGo, Half84
	}
	want := make([]int8, len(dst))
	// All 243 states occur in each parity at k >= 256. Generate a
	// different order in the second parity and in every ten-row block.
	for i := 0; i < m; i += 10 {
		for r := 0; r < 2; r++ {
			for j := range k {
				u := (j*(1+6*r) + r*103 + 17*i) % 243
				// The four low digits form a balanced ternary interval.
				want[(i/5)*k+(j/8)*16+r*8+j%8] = int8(u%81 - 40 + last*(u/81-1))
				for pos := range 5 {
					a[(i+2*pos+r)*k+j] = int8(u%3 - 1)
					u /= 3
				}
			}
		}
	}
	saved := slices.Clone(a)
	if applied, valid := neon(dst, a, m, k); applied && (!valid || !slices.Equal(dst, want)) {
		t.Fatal("NEON layout", m, k)
	}
	if !ref(dst, a, m, k) || !slices.Equal(dst, want) || !slices.Equal(saved, a) {
		t.Fatal("Go layout", m, k)
	}
	p, e := PackColumns(a, m, k, code, false)
	if e != nil || !slices.Equal(p.core.data, want) || p.BackingBytes() != len(want) {
		t.Fatal("plan", m, k, e)
	}
}

func TestWidePrefixLayout(t *testing.T) {
	for _, shape := range [][2]int{{10, 128}, {20, 256}, {30, 384}, {10, 1024}, {10, MaxInner}} {
		m, k := shape[0], shape[1]
		a, d := make([]int8, m*k), make([]int8, m*k/5)
		checkWidePrefix(t, d, a, m, k)
	}
}

func TestWidePrefixInvalid(t *testing.T) {
	const m, k = 20, 128
	a, d := make([]int8, m*k), make([]int8, m*k/5)
	check := func(i int, x int8) {
		a[i] = x
		applied, valid := packFiveBlocks(d, a, m, k)
		if !applied {
			valid = packFiveGo(d, a, m, k)
		}
		if valid || a[i] != x {
			t.Fatal("invalid accepted", i, x)
		}
		applied, valid = packShortBlocks(d, a, m, k)
		if !applied {
			valid = packShortGo(d, a, m, k)
		}
		if valid || a[i] != x {
			t.Fatal("invalid accepted with 84", i, x)
		}
		a[i] = 0
	}
	for i := range a {
		check(i, -128)
		check(i, 2)
	}
	for x := -128; x <= 127; x++ {
		if x >= -1 && x <= 1 {
			continue
		}
		for _, i := range []int{0, 15, 16, 31, k*9 + 3, len(a) - 1} {
			check(i, int8(x))
		}
	}
}
