//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// The last 64-bit load in a compressed eight-record group must stop
// immediately before the guard page. Test two segment boundaries too.
func TestOctetReadBounds(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	for n := 0; n <= 25; n++ {
		for _, k := range []int{773, 8192, 16400} {
			t.Run(fmt.Sprintf("n%d-k%d", n, k), func(t *testing.T) {
				const m = 3
				a := make([]int8, m*k)
				for j := range 96 {
					a[j] = -128
				}
				for j := range n {
					a[m*k-1-23*j] = int8(103*j+91) | 1
					a[k+29*j] = int8(29*j+11) | 1
				}
				b := zipBounded(t, make([]int8, 4*k))
				for i := range b {
					b[i] = int8(i*67 - 128)
				}
				want := oracle4(a, b, m, k)
				dst := zipBounded(t, make([]int32, m*4))
				for mode := Words4; mode <= Index12; mode++ {
					q, err := PackOctets4(a, m, k, mode)
					if err != nil {
						t.Fatal(err)
					}
					q.p.sparse = zipBounded(t, q.p.sparse)
					q.p.dense = zipBounded(t, q.p.dense)
					q.p.desc = zipBounded(t, q.p.desc)
					q.p.outside = zipBounded(t, q.p.outside)
					w := zipBounded(t, make([]uint32, q.WorkLen4()))
					for i, v := range want {
						dst[i] = ^v
					}
					if err := q.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
						t.Fatal(mode, err)
					}
					if q.Mul4(dst, b, w[1:]) != ErrShape {
						t.Fatal("short workspace")
					}
				}
			})
		}
	}
}
