//go:build arm64 && !purego

package tritvector

import (
	"testing"

	"golang.org/x/sys/cpu"
)

func TestKernels(t *testing.T) {
	t.Logf("ASIMD=%t ASIMDDP=%t I8MM=%t", cpu.ARM64.HasASIMD, cpu.ARM64.HasASIMDDP, cpu.ARM64.HasI8MM)
}

type kernel func(*int32, *byte, *int8, int)

func TestNative(t *testing.T) {
	for _, tc := range []struct {
		name string
		on   bool
		f    kernel
	}{
		{"i8mm", cpu.ARM64.HasI8MM, mulI8MM},
		{"dot", cpu.ARM64.HasASIMDDP, mulDot},
		{"neon", cpu.ARM64.HasASIMD, mulNEON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.on {
				t.Skip("CPU support")
			}
			for _, m := range []int{1, 2, 3, 7, 8, 9, 13, 14, 15, 16, 17, 21, 31, 128, 137, 4095, 4096} {
				a, b := sample(m)
				// Walk single signed unit vectors through every K position, including
				// the change from an eight-row block to a pair and a last odd row.
				if m == 137 {
					clear(a)
					for i := range 137 {
						a[128*i+i%128] = int8(1 - 2*(i&1))
					}
				}
				input := make([]byte, 32*m+2)
				input[0], input[len(input)-1] = 0xaa, 0x55
				source := make([]int8, len(a)+1)
				copy(source[1:], a)
				right := make([]int8, len(b)+1)
				copy(right[1:], b)
				if !packNEON(&input[1], &source[1], m) {
					t.Fatal(m)
				}
				guard := make([]int32, 4*m+2)
				guard[0], guard[len(guard)-1] = 1<<30, -1<<30
				tc.f(&guard[1], &input[1], &right[1], m)
				check(t, guard[1:len(guard)-1], reference(a, b))
				if input[0] != 0xaa || input[len(input)-1] != 0x55 || guard[0] != 1<<30 || guard[len(guard)-1] != -1<<30 {
					t.Fatal("guard", m)
				}
			}
		})
	}
}
