//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

func TestScaleBitmap(t *testing.T) {
	for mask := 0; mask < 16; mask++ {
		for v := -128; v <= 127; v++ {
			word := scaleBits(uint16(mask)) * uint32(uint8(v))
			for j := range 4 {
				want := 0
				if mask>>j&1 != 0 {
					want = v
				}
				if int(int8(word>>(8*j))) != want {
					t.Fatalf("invalid byte %d %d %d", mask, v, j)
				}
			}
		}
	}
}

func scaleInputs(f func([]int8, []int8, int, int)) {
	for _, k := range []int{4, 8, 12, 16, 20, 28, 64, 512, 1024, 16384} {
		m := 256
		if k == 16384 {
			m = 19
		}
		a := make([]int8, m*k)
		b := make([]int8, k*4)
		for i := range b {
			b[i] = int8(13*i + 7*(i/3) + i/11 - 128)
		}
		for i := range m {
			v := int8(i)
			for j := range k {
				mask := (i + 3*(j/4) + j/60) & 15
				if i == 6 || i == 12 || i == 128 || mask>>(j&3)&1 != 0 || (i == 7 && j == k-1) {
					a[i*k+j] = v
				}
			}
		}
		f(a, b, m, k)
		if k >= 512 {
			for i := range b {
				b[i] = -128
			}
			for i := 0; i < k; i++ {
				a[i] = -128
			}
			f(a, b, m, k)
		}
	}
}

func TestScaleInputs(t *testing.T) {
	scaleInputs(func(a, b []int8, m, k int) {
		positions, blocks := 0, 0
		for i := 0; i < len(a); i += 4 {
			n := scalarNonzero(a[i : i+4])
			positions += n
			if n != 0 {
				blocks++
			}
		}
		want := jointReference(a, b, m, k)
		for rule := ScalePositions; rule <= ScaleMultiply; rule++ {
			p := TryScale4(a, m, k, rule)
			n := blocks
			if rule == ScalePositions {
				n = positions
			}
			if p == nil || p.Bytes() != 4*m+2*n || p.WorkLen4() != 0 {
				t.Fatal("bytes", rule, k)
			}
			got := make([]int32, 4*m)
			if p.MulGo4(got, b, nil) != nil || !slices.Equal(got, want) {
				t.Fatal("result", rule, k)
			}
			if p.MulGo4(got[:1], b, nil) != ErrShape || p.MulGo4(got, b[1:], nil) != ErrShape {
				t.Fatal("shape")
			}
		}
	})
	for _, shape := range [][2]int{{-1, 4}, {2, 0}, {1, 8}, {2, 2}, {1, 16388}} {
		if TryScale4(make([]int8, 4), shape[0], shape[1], ScalePositions) != nil {
			t.Fatal(shape)
		}
	}
	if TryScale4([]int8{0, -127, -128, 0}, 1, 4, ScaleLookup) != nil || TryScale4(make([]int8, 4), 1, 4, ScaleMultiply+1) != nil {
		t.Fatal("fallback")
	}
}
