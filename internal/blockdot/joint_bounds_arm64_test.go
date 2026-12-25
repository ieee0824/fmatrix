//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
)

func TestJointGuardedFast(t *testing.T) {
	check := func(a, b []int8, m, k int) {
		t.Run(fmt.Sprintf("k%d", k), func(t *testing.T) {
			want := jointReference(a, b, m, k)
			b = zipBounded(t, b)
			if !modalFastOK(b) {
				t.Skip("no SDOT")
			}
			for rule := JointWindows; rule <= JointExact; rule++ {
				p, err := PackJoint4(a, m, k, rule)
				if err != nil {
					t.Fatal(err)
				}
				p.headers = zipBounded(t, p.headers)
				p.col = zipBounded(t, p.col)
				p.val = zipBounded(t, p.val)
				p.quads = zipBounded(t, p.quads)
				p.spans = zipBounded(t, p.spans)
				got := zipBounded(t, make([]int32, len(want)))
				for i, v := range want {
					got[i] = ^v
				}
				if p.Mul4(got, b, nil) != nil || !slices.Equal(got, want) {
					t.Fatal(rule, got, want)
				}
				if p.Mul4(got[:len(got)-1], b, nil) != ErrShape || p.Mul4(got, b[1:], nil) != ErrShape {
					t.Fatal("shape")
				}
				if testing.AllocsPerRun(3, func() {
					if p.Mul4(got, b, nil) != nil {
						panic("joint product")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		})
	}
	jointCases(t, check)
	// Exercise every coefficient and both count orientations separately,
	// including the last possible gap among the first 257 positions.
	for _, k := range []int{1036, 65536} {
		m := 8
		if k == 1036 {
			m = 255
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for i := range b {
			b[i] = int8(89*i + 37*(i/4) + i/31)
		}
		for i := range m {
			x := a[i*k : (i+1)*k]
			v := int8(i + 1)
			if k == 65536 {
				v = int8(127 + i)
				if i == 0 {
					for j := range 256 {
						x[j*256] = v
					}
					x[65535] = v
					continue
				}
				step := 3 + i%3
				for j := 0; j < k; j += step {
					x[j] = v
				}
				x[20] = -1
				copy(x[103:111], []int8{3, 4, 3, 4, 5, 6, 7, 8})
			} else {
				for j := range 257 {
					x[j*4] = v
				}
				x[1035] = v ^ 1
			}
		}
		check(a, b, m, k)
	}
}
