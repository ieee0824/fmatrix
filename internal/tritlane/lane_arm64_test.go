//go:build arm64 && !purego

package tritlane

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestNative(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP || !cpu.ARM64.HasASIMD {
		t.Skip("ASIMDDP required")
	}
	for m := 1; m <= 25; m++ {
		a, b := fixture(m)
		left := make([]int8, 128*m+1)
		copy(left[1:], a)
		code := make([]byte, 32*m+2)
		code[0], code[len(code)-1] = 0x42, 0x24
		if !packNEON(&code[1], &left[1], m) {
			t.Fatal(m)
		}
		packed := slices.Clone(code)
		right := make([]int8, 129)
		out := make([]int32, m+2)
		for j := range 128 {
			clear(right)
			right[1+j] = int8(1 - 2*(j&1))
			orig := slices.Clone(right)
			out[0], out[m+1] = 1<<30, -1<<30
			dotLane(&out[1], &code[1], &right[1], m)
			if !slices.Equal(out[1:m+1], direct(a, right[1:])) {
				t.Fatal(m, j)
			}
			clear(out[1 : m+1])
			dotDup(&out[1], &code[1], &right[1], m)
			if !slices.Equal(out[1:m+1], direct(a, right[1:])) {
				t.Fatal("broadcast", m, j)
			}
			if out[0] != 1<<30 || out[m+1] != -1<<30 || !slices.Equal(code, packed) || code[0] != 0x42 || code[len(code)-1] != 0x24 || !slices.Equal(orig, right) {
				t.Fatal("guard", m, j)
			}
		}
		copy(right[1:], b)
		dotLane(&out[1], &code[1], &right[1], m)
		if !slices.Equal(out[1:m+1], direct(a, b)) {
			t.Fatal("fresh right", m)
		}
	}
}
