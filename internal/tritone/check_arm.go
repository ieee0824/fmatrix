//go:build arm.6 && !purego

package tritone

// CheckARM compares all 512 table words with the Go builders and all
// outputs with scalar products. Run once before using the probe, not in
// the measured loop. The right vector deliberately starts at all residues.
func CheckARM() bool {
	const m = 64
	const guard = 0x716abcd2
	var right [131]int8
	var reference [512]uint32
	var w [514]uint32
	var dst [m + 2]int32
	for _, signs := range []bool{false, true} {
		a := make([]int8, 128*m)
		for i := range m {
			for j := range 128 {
				if signs {
					bit := [32]int{0, 1, 2, 3, 4, 5, 0, 1, 2, 3, 4, 5, 0, 1, 2, 3, 4, 0, 1, 2, 3, 4, 0, 1, 2, 3, 4, 0, 1, 2, 3, 4}[j&31]
					a[128*i+j] = int8(2*((i>>bit)&1) - 1)
				} else {
					div := [8]int{1, 3, 9, 1, 3, 9, 1, 3}[j&7]
					a[128*i+j] = int8(i/div%3) - 1
				}
			}
		}
		p, e := Pack(a, m)
		if e != nil || p.signs != signs {
			return false
		}
		for off := range 4 {
			b := right[off : off+128]
			for j := range b {
				b[j] = int8(61*j + 19*off)
				if off == 0 {
					b[j] = -128
				}
				if off == 1 {
					b[j] = 127
				}
			}
			if signs {
				buildSignsGo(reference[:], b)
			} else {
				buildTritsGo(reference[:], b)
			}
			for j := range w {
				w[j] = guard
			}
			for j := range dst {
				dst[j] = guard
			}
			if !native(p, dst[1:m+1], b, w[1:513]) || w[0] != guard || w[513] != guard ||
				dst[0] != guard || dst[m+1] != guard {
				return false
			}
			for j, v := range reference {
				if v != w[j+1] {
					return false
				}
			}
			for i := range m {
				var sum int32
				for j, x := range a[128*i : 128*i+128] {
					sum += int32(x) * int32(b[j])
				}
				if sum != dst[i+1] {
					return false
				}
			}
		}
	}
	return true
}
