//go:build arm.6 && !purego

package tritdenseone

// CheckARM verifies both builders, all row remainders and consecutive
// four-row blocks against scalar products before starting a probe.
func CheckARM() bool {
	const guard = 0x752cd8ef
	var src [11 * 128]int8
	for i := range src {
		switch i / 128 {
		case 0:
			src[i] = -128
		case 1:
			src[i] = 127
		default:
			src[i] = int8(59*i + 17*(i/128) + i*i)
		}
	}
	var raw [131]int8
	var dst [13]int32
	var w [66]uint32
	var ref [64]uint32
	for m := 1; m <= 11; m++ {
		p, err := Pack(src[:m*128], m)
		if err != nil {
			return false
		}
		for offset := range 4 {
			b := raw[offset : offset+128]
			for pattern := range 3 {
				for j := range b {
					b[j] = -128
					if pattern == 1 {
						b[j] = 127
					}
					if pattern == 2 {
						b[j] = int8(37*j + 91*offset)
					}
				}
				for i := range w {
					w[i] = guard
				}
				for i := range dst {
					dst[i] = guard
				}
				buildGo(ref[:], b)
				if !native(p, dst[1:m+1], b, w[1:65]) || w[0] != guard || w[65] != guard ||
					dst[0] != guard || dst[m+1] != guard {
					return false
				}
				for i, x := range ref {
					if w[i+1] != x {
						return false
					}
				}
				for i := range m {
					var y int32
					for j, x := range b {
						y += int32(x) * int32(src[128*i+j])
					}
					if dst[i+1] != y {
						return false
					}
				}
			}
		}
	}
	return true
}
