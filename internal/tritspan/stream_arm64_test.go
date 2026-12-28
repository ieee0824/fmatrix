//go:build !purego

package tritspan

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestStreamI8MM(t *testing.T) {
	if !cpu.ARM64.HasI8MM {
		t.Skip("I8MM unavailable")
	}
	const m, k = 95, 128
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8((i+i/7)%3) - 1
	}
	p, e := Pack(a, m, k)
	if e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{1, 2} {
		b := make([]int8, n*k)
		for i := range b {
			b[i] = int8(113*i - 128)
		}
		want := wideExpected(a, b, m, k, n)
		for _, rows := range []int{16, 48} {
			d := make([]int32, m*n)
			if !streamNative(d, p.data, b, m, k, n, rows) || !slices.Equal(want, d) {
				t.Fatal(n, rows)
			}
		}
	}
}
