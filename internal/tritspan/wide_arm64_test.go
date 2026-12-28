//go:build !purego

package tritspan

import (
	"slices"
	"testing"

	"fmatrix/internal/tritright"
	"golang.org/x/sys/cpu"
)

// Ensure the host comparison actually visits the hand-written readers
// when the hardware supports them. Test all row paths in one call.
func TestWideI8MM(t *testing.T) {
	if !cpu.ARM64.HasI8MM {
		t.Skip("I8MM unavailable")
	}
	const m, k = 31, 128
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8((i+(i/17))%3) - 1
	}
	p, e := Pack(a, m, k)
	if e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{6, 8} {
		b := make([]int8, k*n)
		for i := range b {
			b[i] = int8(37*i + 23*(i%29))
		}
		w := make([]int8, k*n)
		dst := make([]int32, n*m)
		if !tritright.Pack(w, b, k, n) || !wideNative(dst, p.data, w, m, k, n) ||
			!slices.Equal(dst, wideExpected(a, b, m, k, n)) {
			t.Fatal(n)
		}
	}
}
