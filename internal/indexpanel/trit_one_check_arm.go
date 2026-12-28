//go:build arm.6 && armprobe && onecolprobe && tritprobe && !purego && !zeroprobe

package indexpanel

// CheckTritRawOneARM exercises every valid entry into each unrolled
// run and three independent right columns, including the -128 endpoint.
func CheckTritRawOneARM() bool {
	const m = 130
	var left [128 * m]int8
	for i := 0; i < 129; i++ {
		for j := range 128 {
			left[128*i+((37*j+127)&127)] = 1
			if j < i {
				left[128*i+((37*j+127)&127)] = -1
			}
		}
	}
	p, err := PackTrit(left[:], m, 128, TritRaw, 2*m+129*128, nil)
	if err != nil {
		return false
	}
	var b [129]int8
	var expected [m]int32
	var out [m + 2]int32
	for j := range 3 {
		for i := range b {
			b[i] = int8(i*17 - j)
			if j == 0 {
				b[i] = -128
			}
			if j == 1 {
				b[i] = 127
			}
		}
		p.rawOneGo(expected[:], b[1:])
		if p.Mul1(out[1:1+m], b[1:], nil) != nil || out[0] != 0 || out[m+1] != 0 {
			return false
		}
		for i, x := range expected {
			if out[i+1] != x {
				return false
			}
		}
	}
	return true
}
