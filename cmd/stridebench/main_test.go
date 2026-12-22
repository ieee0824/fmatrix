package main

import (
	"testing"
	"unsafe"
)

func TestSameValuesAndAddress(t *testing.T) {
	for _, offset := range []int{0, 68, 16380} {
		for _, d := range [][3]int{{1, 1, 1}, {17, 71, 3}, {67, 33, 4}} {
			p := generate(d[0], d[1], d[2], 42)
			x := aligned[int8](99, offset)
			y := aligned[float32](99, offset)
			if uintptr(unsafe.Pointer(&x[0]))%16384 != uintptr(offset) || uintptr(unsafe.Pointer(&y[0]))%16384 != uintptr(offset) {
				t.Fatal(offset)
			}
			a, _ := build[int8](p, "i8", offset, []int{0, 4, 32, 128}, "1x1,7x16,64x32", false, false)
			b, _ := build[float32](p, "f32", offset, []int{0, 4, 32, 128}, "1x1,7x16,64x32", false, false)
			for _, f := range append(a, b...) {
				p.check(f)
			}
		}
	}
}
