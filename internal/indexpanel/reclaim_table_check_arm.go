//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var reclaimTableChecked bool

// CheckReclaimTableARM stresses each of the four byte alignments,
// both cases of in-place replacement and all three short suffixes.
// Every instruction also depends on the previous result. This stricter
// test detects loading the next x or y before the preceding write.
func CheckReclaimTableARM() bool {
	if reclaimTableChecked {
		return true
	}
	var table [520]uint32
	at := 2
	if uintptr(unsafe.Pointer(&table[at]))&7 != 0 {
		at++
	}
	var code [3*256 + 16]byte
	base := 4 + int(-uintptr(unsafe.Pointer(&code[0]))&3)
	for skew := range 4 {
		off := base + skew
		for j := range code {
			code[j] = 0xa5
		}
		p := code[off : off+3*256]
		for i := range 256 {
			z, prev, far := byte(1+i%255), byte(1+(i+254)%255), byte(1+(i+91)%255)
			x, y := prev, far
			switch i & 3 {
			case 0:
				x, y = z, prev
			case 1:
				y = z
			case 3:
				x, y = far, prev
			}
			p[3*i], p[3*i+1], p[3*i+2] = x, y, z
		}
		saved := code
		for _, n := range [...]int{1, 2, 3, 4, 5, 6, 7, 8, 15, 16, 17, 31, 32, 33, 127, 128, 253, 254, 255, 256} {
			for i := range table {
				table[i] = 0x81807fff + 0x76549bad*uint32(i+n)
			}
			// Include adjacent guards and the unchanged origin in the
			// comparison. Add the low and high lanes independently.
			want := table
			for i := range n {
				x, y, z := at+2*int(p[3*i]), at+2*int(p[3*i+1]), at+2*int(p[3*i+2])
				for j := range 2 {
					a, b := want[x+j], want[y+j]
					lo := uint16(a) + uint16(b)
					hi := uint16(a>>16) + uint16(b>>16)
					want[z+j] = uint32(lo) | uint32(hi)<<16
				}
			}
			reclaimTableARM(&table[at], &p[0], n)
			if table != want || code != saved {
				return false
			}
		}
	}
	reclaimTableChecked = true
	return true
}
