//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// The last 64-bit load in a compressed group must stop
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
				for mode := Words4; mode <= Walk8; mode++ {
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

// Exercise t=15, an odd tail, adjacent frames and the very last byte
// of the right table. The last quartet ends just before an inaccessible page.
func TestFrameTerminalQuartets(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	for _, n := range []int{5, 9, 13, 53, 57, 61, 62, 65, 66, 118, 122} {
		t.Run(fmt.Sprintf("n%d", n), func(t *testing.T) {
			const k = 8192
			a := make([]int8, k)
			for j := range n {
				a[k-3-8*j], a[k-1-8*j] = -128, 127
			}
			b := zipBounded(t, make([]int8, 4*k))
			for i := range b {
				b[i] = int8(75*i + 9)
			}
			dst := zipBounded(t, make([]int32, 4))
			want := oracle4(a, b, 1, k)
			for _, mode := range []int{FrameFour, FrameEight, Split12, Base8, Right8, Paired8, RightPaired8, Raw8, Walk8} {
				q, err := PackOctets4(a, 1, k, mode)
				if err != nil {
					t.Fatal(err)
				}
				expected := n/61*15 + max(0, n%61-1)/4
				if mode >= Split12 {
					expected = n / 8
				}
				if q.Records() != n || q.Groups() != expected {
					t.Fatal(n, q.Records(), q.Groups())
				}
				q.p.sparse = zipBounded(t, q.p.sparse)
				q.p.desc = zipBounded(t, q.p.desc)
				w := zipBounded(t, make([]uint32, q.WorkLen4()))
				for i, v := range want {
					dst[i] = ^v
				}
				if err := q.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
					t.Fatal(mode, dst, want, err)
				}
			}
		})
	}
}

func TestRightTerminalAndMixed(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	for _, k := range []int{509, 510, 511, 512, 8192, 8192 + 509, 16384} {
		b := zipBounded(t, make([]int8, 4*k))
		for i := range b {
			b[i] = int8(71*i + 33)
		}
		for d := 0; d < 3; d++ {
			for _, tail := range []int{0, 7, 8, 15} {
				a := pairsOfOctets(k, d, tail)
				want := oracle4(a, b, 64, k)
				for _, mode := range []int{Right8, Paired8, RightPaired8, Raw8, Walk8} {
					q, err := PackOctets4(a, 64, k, mode)
					if err != nil {
						t.Fatal(err)
					}
					q.p.sparse = zipBounded(t, q.p.sparse)
					q.p.dense = zipBounded(t, q.p.dense)
					q.p.desc = zipBounded(t, q.p.desc)
					q.p.outside = zipBounded(t, q.p.outside)
					dst := zipBounded(t, make([]int32, len(want)))
					w := zipBounded(t, make([]uint32, q.WorkLen4()))
					if err := q.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
						t.Fatal(k, d, tail, mode, err)
					}
				}
			}
		}
	}
}
