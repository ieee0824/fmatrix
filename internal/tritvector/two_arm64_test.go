//go:build arm64 && !purego

package tritvector

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestMul2Native(t *testing.T) {
	for _, tc := range []struct {
		name string
		on   bool
		f    kernel
	}{
		{"i8mm", cpu.ARM64.HasI8MM, twoMM},
		{"dot", cpu.ARM64.HasASIMDDP, twoDot},
		{"neon", cpu.ARM64.HasASIMD, twoNEON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.on {
				t.Skip("CPU support")
			}
			for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 23, 33, 129, 137, 4095, 4096} {
				a, b := twoInput(m)
				if m == 137 {
					clear(a)
					for i := range m {
						a[i*128+i%128] = int8(1 - 2*(i&1))
					}
				}
				p, err := Pack(a, m, 2048)
				if err != nil {
					t.Fatal(err)
				}
				data := make([]byte, len(p.data)+2)
				copy(data[1:], p.data)
				right := make([]int8, len(b)+2)
				for q := range 2 {
					if q == 1 {
						for j := range b {
							b[j] = -128
						}
					}
					copy(right[1:], b)
					guard := make([]int32, 2*m+2)
					guard[0], guard[2*m+1] = 1<<30, -1<<30
					tc.f(&guard[1], &data[1], &right[1], m)
					expect := twoReference(a, b)
					if !slices.Equal(guard[1:2*m+1], expect) {
						for i, x := range expect {
							if x != guard[i+1] {
								t.Fatalf("m=%d i=%d got=%d want=%d", m, i, guard[i+1], x)
							}
						}
					}
					if !slices.Equal(p.data, data[1:len(data)-1]) || !slices.Equal(b, right[1:257]) || guard[0] != 1<<30 || guard[2*m+1] != -1<<30 || data[0]|data[len(data)-1] != 0 || right[0]|right[len(right)-1] != 0 {
						t.Fatal("guard", m)
					}
				}
			}
		})
	}
}
