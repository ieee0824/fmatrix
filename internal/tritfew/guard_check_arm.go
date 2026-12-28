//go:build arm.6 && !purego

package tritfew

import "unsafe"

// CheckGuardARM compares the aligned occupancy loop with scalar counts,
// exercising every eight-bit pattern, then a 31-row tail. No input is
// trusted as ternary by the top-level Guard until final packing succeeds.
func CheckGuardARM() bool {
	var src [32 * 32]uint32
	a := unsafe.Slice((*int8)(unsafe.Pointer(&src[0])), 128*32)
	var got [34]uint16
	const guard = 0xacea
	for g := 0; g < 256; g += 32 {
		for i := range 32 {
			for j := range 128 {
				bit := ((g + i + 37*(j/8)) >> (j & 7)) & 1
				a[128*i+j] = int8(bit * (1 - 2*((j+i)&1)))
			}
		}
		for _, m := range []int{1, 31, 32} {
			for i := range got {
				got[i] = guard
			}
			guardCountARM(&a[0], &guardCounts[0], &got[1], m)
			if got[0] != guard || got[m+1] != guard {
				return false
			}
			for i := range m {
				t, h := 0, 0
				r := a[128*i : 128*i+128]
				for j, x := range r {
					if x != 0 {
						t++
					}
					if j%8 == 0 || j%8 == 3 || j%8 == 6 {
						if x != 0 || r[j+1] != 0 || (j%8 != 6 && r[j+2] != 0) {
							h++
						}
					}
				}
				if got[i+1] != uint16(t+h*256) {
					return false
				}
			}
		}
	}
	return true
}
