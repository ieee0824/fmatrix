//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
)

func TestScaleGuardedFast(t *testing.T) {
	scaleInputs(func(a, b []int8, m, k int) {
		t.Run(fmt.Sprintf("k%d", k), func(t *testing.T) {
			want := jointReference(a, b, m, k)
			b = zipBounded(t, b)
			if !modalFastOK(b) {
				t.Skip("no SDOT")
			}
			for rule := ScalePositions; rule <= ScaleMultiply; rule++ {
				p := TryScale4(a, m, k, rule)
				p.rows = zipBounded(t, p.rows)
				p.data = zipBounded(t, p.data)
				got := zipBounded(t, make([]int32, m*4))
				for i := range got {
					got[i] = ^want[i]
				}
				if p.Mul4(got, b, nil) != nil || !slices.Equal(got, want) {
					for i, x := range got {
						if x != want[i] {
							t.Fatalf("rule %d width %d i=%d got %d want %d", rule, k, i, x, want[i])
						}
					}
					t.Fatal("mul")
				}
				if p.Mul4(got[:1], b, nil) != ErrShape || p.Mul4(got, b[1:], nil) != ErrShape {
					t.Fatal("shape")
				}
				if testing.AllocsPerRun(5, func() {
					if p.Mul4(got, b, nil) != nil {
						panic("scale")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		})
	})
}
