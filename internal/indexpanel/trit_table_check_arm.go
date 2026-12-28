//go:build arm.6 && armprobe && tritprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var tritTableChecked bool

// CheckTritTableARM covers every byte in every column at both legal
// word alignments. The untouched suffix is checked even in mode zero.
func CheckTritTableARM() bool {
	if tritTableChecked {
		return true
	}
	var input [132]uint32
	var output [1028]uint32
	at := 1
	if uintptr(unsafe.Pointer(&output[at]))&7 != 0 {
		at++
	}
	const poison = uint32(0x7491c205)
	order := [4][4]int16{{1}, {1, -1}, {1, -1, 2, -2}, {1, 2}}
	for phase := range 4 {
		b := (*[512]int8)(unsafe.Pointer(&input[1+phase/2]))
		for i := range 128 {
			for j := range 4 {
				// For each alignment the two phases cover all residues
				// modulo 256. Different odd strides distinguish the lanes.
				b[4*i+j] = int8((2*i+phase%2)*(2*j+1) + 53*j + 29*(phase/2))
			}
		}
		original := input
		for _, mode := range [...]int{0, 1, 2, 3, -1, 4, 256} {
			for j := range output {
				output[j] = poison
			}
			tritTableARM(&output[at], &b[0], mode)
			if input != original {
				return false
			}
			end := at
			if 0 <= mode && mode <= 3 {
				for i := range 128 {
					for _, factor := range order[mode] {
						if factor == 0 {
							break
						}
						for lane := range 2 {
							lo := int16(b[4*i+lane]) * factor
							hi := int16(b[4*i+lane+2]) * factor
							if output[end] != uint32(uint16(lo))|uint32(uint16(hi))<<16 {
								return false
							}
							end++
						}
					}
				}
			}
			for j, v := range output {
				if (j < at || j >= end) && v != poison {
					return false
				}
			}
		}
	}
	tritTableChecked = true
	return true
}
