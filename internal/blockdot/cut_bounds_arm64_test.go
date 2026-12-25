//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
)

func TestCutGuardedFast(t *testing.T) {
	cutCases(func(a, b []int8, m, k, limit int, opt bool) {
		t.Run(fmt.Sprintf("%d-%d-%t", k, limit, opt), func(t *testing.T) {
			if !modalFastOK(b) {
				t.Skip("no fast path")
			}
			p := TryCut4(a, m, k, limit, opt)
			if p == nil {
				t.Fatal("pack")
			}
			p.size = zipBounded(t, p.size)
			p.positions = zipBounded(t, p.positions)
			p.refs = zipBounded(t, p.refs)
			p.headers = zipBounded(t, p.headers)
			want := jointReference(a, b, m, k)
			w := zipBounded(t, make([]uint32, p.WorkLen4()))
			dst := zipBounded(t, make([]int32, len(want)))
			b = zipBounded(t, b)
			for i := range dst {
				dst[i] = ^want[i]
			}
			for i := range w {
				w[i] = 0x43219876
			}
			if p.Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
				t.Fatal("wrong product", dst, want)
			}
			if p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst, b[1:], w) != ErrShape ||
				(len(w) != 0 && p.Mul4(dst, b, w[1:]) != ErrShape) {
				t.Fatal("shape")
			}
			if testing.AllocsPerRun(3, func() {
				if p.Mul4(dst, b, w) != nil {
					panic("mul")
				}
			}) != 0 {
				t.Fatal("allocation")
			}
		})
	})
}
