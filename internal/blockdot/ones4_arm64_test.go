//go:build chainbench && !purego

package blockdot

import (
	"golang.org/x/sys/cpu"
	"slices"
	"testing"
)

func TestUnitRows(t *testing.T) {
	for _, bad := range []int8{-128, -1, 2, 127} {
		if TryOnes4([]int8{1, bad}, 1, 2) != nil {
			t.Fatal(bad)
		}
	}
	for _, k := range []int{1, 2, 3, 4, 7, 128, 255, 256, 257, 512, 65536} {
		const m = 7
		a := make([]int8, m*k)
		b := make([]int8, 4*k)
		for j := range k {
			for i := range m {
				if i > 0 && (j%7 < i || j == k-1 || i == m-1) {
					a[i*k+j] = 1
				}
			}
			for d := range 4 {
				b[4*j+d] = int8(j + 31*d)
			}
		}
		p := TryOnes4(a, m, k)
		if p == nil || p.Bytes() != 4*m+2*scalarNonzero(a) || p.WorkLen4() != 0 {
			t.Fatal(k)
		}
		want := modalWant(a, b, m, k)
		clear(a)
		y := make([]int32, 4*m)
		if p.Mul4(y, b, nil) != nil || !slices.Equal(y, want) {
			t.Fatal(k, y, want)
		}
		if cpu.ARM64.HasASIMDDP && testing.AllocsPerRun(2, func() { _ = p.Mul4(y, b, nil) }) != 0 {
			t.Fatal("allocation")
		}
	}
}
