//go:build arm.6 && armprobe && arborprobe && biasprobe && !zeroprobe && !purego

package indexpanel

import "unsafe"

// CheckBiasARM exercises all row lengths and both ends of the selector
// range before the QEMU guest enables either measurement region.
func CheckBiasARM() bool {
	var data [514]uint32
	w := data[:]
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		w = w[1:]
	}
	var rows [132]byte
	var out [14]int32
	bias := [4]int32{-13, 12, 16, -17}
	putRoundEntry(w, 255, codeInput([]int8{-13, 12, 16, -17}, 0, false))
	for j := 0; j < 255; j++ {
		putRoundEntry(w, j, codeInput([]int8{-128, 127, int8(j), int8(254 - j)}, 0, false))
	}
	for n := 0; n <= 128; n++ {
		// An empty row, a row of n terms and a one-term row.
		rows[0], rows[1], rows[2+n], rows[3+n] = 0, byte(n), 1, 254
		sum := bias
		for i := 0; i < n; i++ {
			j := byte(2 * i)
			rows[2+i] = j
			sum[0] -= 128
			sum[1] += 127
			sum[2] += int32(int8(j))
			sum[3] += int32(int8(254 - j))
		}
		for _, fn := range [...]func(*int32, *byte, *uint32, *uint32, int){biasControlARM, biasEarlyARM} {
			for i := range out {
				out[i] = 0x6abc1234
			}
			fn(&out[1], &rows[0], &w[0], &w[510], 3)
			if out[0] != 0x6abc1234 || out[13] != 0x6abc1234 ||
				[4]int32(out[1:5]) != bias || [4]int32(out[5:9]) != sum ||
				[4]int32(out[9:13]) != [4]int32{-141, 139, 14, -17} {
				return false
			}
		}
	}
	return true
}
