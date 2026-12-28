//go:build arm64 && !purego

package tritlane

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestRowsNative(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP || !cpu.ARM64.HasASIMD {
		t.Skip("ASIMDDP required")
	}
	for _, m := range []int{16, 32, 48, 128} {
		a, _ := fixture(m)
		left := make([]int8, 128*m+1)
		copy(left[1:], a)
		code := make([]byte, 32*m+2)
		code[0], code[len(code)-1] = 0x66, 0x73
		if !tilePackNEON(&code[1], &left[1], m) {
			t.Fatal(m)
		}
		packed := slices.Clone(code)
		guard := make([]int32, m+2)
		right := make([]int8, 129)
		for j := range 128 {
			clear(right)
			right[1+j] = -128 + int8(j)
			orig := slices.Clone(right)
			guard[0], guard[m+1] = 1<<30, -1<<30
			tileDot(&guard[1], &code[1], &right[1], m)
			if !slices.Equal(guard[1:m+1], direct(a, right[1:])) {
				t.Fatal(m, j)
			}
			if guard[0] != 1<<30 || guard[m+1] != -1<<30 || code[0] != 0x66 || code[len(code)-1] != 0x73 || !slices.Equal(code, packed) || !slices.Equal(right, orig) {
				t.Fatal("guard", m, j)
			}
		}
	}
}
