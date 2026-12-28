//go:build arm.6 && armprobe && braidprobe && !zeroprobe && !purego

package indexpanel

import "unsafe"

// Reject each of the 896 forbidden bits while all other input bits are
// ones, including those which disappear into adjacent bytes. Tables
// are built only once per variant before testing the actual scan.
func CheckBraidARM() bool {
	var left [32]uint32
	var right [128]uint32
	var dst [6]int32
	var space [4228]uint32
	off := 2 + int(uintptr(unsafe.Pointer(&space[0]))&4)>>2
	a := unsafe.Slice((*int8)(unsafe.Pointer(&left[0])), 128)
	b := unsafe.Slice((*int8)(unsafe.Pointer(&right[0])), 512)
	for i := range left {
		left[i] = 0x01010101
	}
	for i := range right {
		right[i] = 0x01ff7f80
	}
	dst[0], dst[5] = 19, 23
	for mode := BraidFold32; mode <= BraidPipe74; mode++ {
		p := Braid{a, 1, mode, mode.layout()}
		end := off + p.WorkLen4()
		tmp := space[off:end:end]
		space[off-1], space[end] = 25, 29
		if v, ok := p.nativeBraid(dst[1:5], b, tmp); !ok || v != 0x01010101 ||
			dst[1] != -16384 || dst[2] != 16256 || dst[3] != -128 || dst[4] != 128 {
			return false
		}
		for j := range a {
			for bit := 1; bit <= 7; bit++ {
				a[j] = int8(1<<bit) | 1
				var v uint32
				if mode <= BraidCarry32 {
					v = braid32ARM(&dst[1], &a[0], &b[0], &tmp[0], 1, int(mode))
				} else {
					v = braidScanARM(&dst[1], &a[0], &tmp[0], 1, int(mode))
				}
				if v&0xfefefefe == 0 {
					return false
				}
			}
			a[j] = 1
		}
		if dst[0] != 19 || dst[5] != 23 || space[off-1] != 25 || space[end] != 29 {
			return false
		}
	}
	return true
}
