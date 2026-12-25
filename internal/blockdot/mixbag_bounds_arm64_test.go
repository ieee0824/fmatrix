//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
)

func TestMixBagProtected(t *testing.T) {
	mixBagCases(func(a, b []int8, m, k int) {
		t.Run(fmt.Sprintf("%dx%d", m, k), func(t *testing.T) {
			b = zipBounded(t, b)
			if !modalFastOK(b) {
				t.Skip("no SDOT")
			}
			want := jointReference(a, b, m, k)
			got := zipBounded(t, make([]int32, m*4))
			for rule := MixBagBytes; rule <= MixBagSplit; rule++ {
				p := TryMixBag4(a, m, k, rule)
				p.positions = zipBounded(t, p.positions)
				p.header = zipBounded(t, p.header)
				p.values = zipBounded(t, p.values)
				p.runs = zipBounded(t, p.runs)
				p.rows = zipBounded(t, p.rows)
				for i := range got {
					got[i] = ^want[i]
				}
				if p.Mul4(got, b, nil) != nil || !slices.Equal(got, want) {
					for i, v := range got {
						if v != want[i] {
							t.Fatalf("rule %d at %d got %d expected %d", rule, i, v, want[i])
						}
					}
					t.Fatal("product")
				}
				if p.Mul4(got[1:], b, nil) != ErrShape || p.Mul4(got, b[:1], nil) != ErrShape {
					t.Fatal("shape")
				}
				if testing.AllocsPerRun(3, func() {
					if p.Mul4(got, b, nil) != nil {
						panic("bag")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		})
	})
}
