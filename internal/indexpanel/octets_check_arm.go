//go:build arm.6 && armprobe && octetprobe && !zeroprobe && !purego

package indexpanel

import "unsafe"

// CheckOctetARM runs outside both measurement regions in the QEMU guest.
// Use aligned arrays with canaries and avoid mutating the input matrix.
func CheckOctetARM() bool {
	var in [8]uint32
	var out [3]uint32
	src := unsafe.Slice((*byte)(unsafe.Pointer(&in[0])), 32)
	dst := unsafe.Slice((*byte)(unsafe.Pointer(&out[1])), 4)
	out[0], out[2] = 0x33771122, 0x88114422
	for i := 0; i < 256; i++ {
		for j := range src {
			src[j] = byte((i+79*(j/8))>>(j&7)) & 1
		}
		for r := 0; r < 2; r++ {
			if octetARM(&dst[0], &src[0], 1, r != 0)&0xfefefefe != 0 {
				return false
			}
			for j := range dst {
				want := byte(i + 79*j)
				if r != 0 && j&1 == 0 {
					want = -want
				}
				if dst[j] != want {
					return false
				}
			}
		}
	}
	for j := range src {
		save := src[j]
		for mask := 2; mask <= 128; mask *= 2 {
			src[j] = byte(mask)
			if octetARM(&dst[0], &src[0], 1, true)&0xfefefefe == 0 ||
				octetARM(&dst[0], &src[0], 1, false)&0xfefefefe == 0 {
				return false
			}
		}
		src[j] = save
	}
	return out[0] == 0x33771122 && out[2] == 0x88114422
}
