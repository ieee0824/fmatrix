//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLedgeCut(t *testing.T) {
	for _, kib := range []int{8, 10, 12, 14, 16} {
		for donor := 0; donor <= 256; donor++ {
			for step := -4; step <= 4; step++ {
				var b [8]byte
				binary.LittleEndian.PutUint16(b[4:], uint16(128*kib+donor+step))
				binary.LittleEndian.PutUint16(b[6:], uint16(donor))
				if ledgeOver(b[:], kib) != (step > 0) {
					t.Fatal("threshold", kib, donor, step)
				}
			}
		}
	}
}

func TestLedge(t *testing.T) {
	rng := rand.New(rand.NewPCG(78, 16))
	var selected [5]int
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
		for _, kib := range []int{8, 10, 12, 14, 16} {
			out, err := PackLedge(a, m, 128, 16, kib)
			if err != nil {
				t.Fatal(n, kib, err)
			}
			p := base
			if ledgeOver(base.data, kib) {
				selected[kib/2-4]++
				p = changed
			}
			if !slices.Equal(out.data, p.data) {
				t.Fatal("plan", n, kib)
			}
			dst := make([]int32, m*4)
			if out.Mul4(dst, b, make([]uint32, out.WorkLen4())) != nil || !slices.Equal(dst, want) {
				t.Fatal("product", n, kib)
			}
		}
	}
	if selected[4] < 1 || selected[0] >= 16 {
		t.Fatal("coverage", selected)
	}
	for j := 1; j < 5; j++ {
		if selected[j] >= selected[j-1] {
			t.Fatal("order", selected)
		}
	}
	if _, err := PackLedge(nil, 0, 128, 16, 12); err != ErrShape {
		t.Fatal("empty")
	}
	for _, kib := range []int{-1, 0, 6, 9, 15, 18} {
		if _, err := PackLedge(make([]int8, 128), 1, 128, 16, kib); err != ErrShape {
			t.Fatal("kib", kib)
		}
	}
}
