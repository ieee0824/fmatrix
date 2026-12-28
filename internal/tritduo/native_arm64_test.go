//go:build arm64 && !purego

package tritduo

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Exercise each input column in isolation, also on unaligned addresses.
func TestNative(t *testing.T) {
	if !cpu.ARM64.HasASIMD {
		t.Skip("requires NEON")
	}
	for _, m := range []int{8, 16, 24, 32} {
		a, _ := fixture(m)
		left := make([]int8, 128*m+1)
		copy(left[1:], a)
		for _, balanced := range []bool{false, true} {
			packer, one, two := packNEON, dotOne, mmTwo
			if balanced {
				packer, one, two = signedPackNEON, signedOne, signedTwo
			}
			data := make([]byte, 32*m+2)
			data[0], data[len(data)-1] = 0x36, 0x7c
			if !packer(&data[1], &left[1], m) || data[0] != 0x36 || data[len(data)-1] != 0x7c || !slices.Equal(a, left[1:]) {
				t.Fatal("pack", m, balanced)
			}
			orig := slices.Clone(data)
			for j, run := range []func(*int32, *byte, *int8, int){one, two} {
				if j == 0 && !cpu.ARM64.HasASIMDDP || j == 1 && !cpu.ARM64.HasI8MM {
					continue
				}
				n := j + 1
				right := make([]int8, n*128+1)
				dst := make([]int32, m*n+2)
				dst[0], dst[m*n+1] = 1<<30, -1<<30
				for k := range 128 {
					clear(right)
					right[1+n*k] = -128
					if n == 2 {
						right[2+n*k] = 127
					}
					saved := slices.Clone(right)
					run(&dst[1], &data[1], &right[1], m)
					if !slices.Equal(dst[1:m*n+1], direct(a, right[1:], n)) {
						t.Fatal("basis", m, n, k, balanced)
					}
					if dst[0] != 1<<30 || dst[m*n+1] != -1<<30 || !slices.Equal(saved, right) || !slices.Equal(orig, data) {
						t.Fatal("guard", m, n, k, balanced)
					}
				}
			}
		}
	}
}
