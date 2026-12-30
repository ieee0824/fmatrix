//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestVariedCut(t *testing.T) {
	for _, ways := range []int{3, 4} {
		for donor := 0; donor <= 256; donor++ {
			for step := -4; step <= 4; step++ {
				var b [8]byte
				binary.LittleEndian.PutUint16(b[4:], uint16(512*ways+donor+step))
				binary.LittleEndian.PutUint16(b[6:], uint16(donor))
				if shadeOver(b[:], ways) != (step > 0) {
					t.Fatal("threshold", ways, donor, step)
				}
			}
		}
	}
}

func TestVaried(t *testing.T) {
	rng := rand.New(rand.NewPCG(77, 16))
	var selected [2]int
	for n := 1; n <= 16; n++ {
		m := 1024 + n
		a := make([]int8, m*128)
		b := make([]int8, 512)
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		for i := range m {
			for j := range n * 8 {
				a[i*128+j] = int8(rng.IntN(2))
			}
		}
		base, err := PackRelay(a, m, 128, 16, RelayProfit)
		if err != nil {
			t.Fatal(n, err)
		}
		changed, err := PackShadeRelay(a, m, 128, 16, ShadeTwo)
		if err != nil {
			t.Fatal(n, err)
		}
		want := relayDirect(a, b, m, 128)
		for _, ways := range []int{3, 4} {
			out, err := PackVaried(a, m, 128, 16, ways)
			if err != nil {
				t.Fatal(n, ways, err)
			}
			p := base
			if shadeOver(base.data, ways) {
				selected[ways-3]++
				p = changed
			}
			if !slices.Equal(out.data, p.data) {
				t.Fatal("plan", n, ways)
			}
			dst := make([]int32, m*4)
			if out.Mul4(dst, b, make([]uint32, out.WorkLen4())) != nil || !slices.Equal(dst, want) {
				t.Fatal("product", n, ways)
			}
		}
	}
	if selected[1] < 1 || selected[0] <= selected[1] || selected[0] >= 16 {
		t.Fatal("coverage", selected)
	}
	if _, err := PackVaried(nil, 0, 128, 16, 3); err != ErrShape {
		t.Fatal("empty")
	}
	if _, err := PackVaried(nil, 0, 128, 16, 5); err != ErrShape {
		t.Fatal("ways")
	}
}
