//go:build arm.6 && armprobe && maskprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var tritSkipChecked bool

// Four lists with all counts, plus mixed dense and sparse records.
// Each complete list includes group 15 to check end-of-bank addresses.
func tritSkipSample(i int, row *[128]int8) {
	clear(row[:])
	if i < 64 {
		for k := range i % 16 {
			g := i/32*16 + 15 - k
			mask := (14-k+i%16)%15 + 1
			for j := range 4 {
				if mask>>j&1 != 0 {
					row[4*g+j] = 1 - 2*int8(i/16&1)
				}
			}
		}
		return
	}
	for j := range row {
		switch i {
		case 64:
			row[j] = 1
		case 65:
			row[j] = -1
		case 66:
			// Four list counts 7,7,8,7. The second half must be dense
			// in half mode, while the whole row fits in sparse mode.
			if j%4 < 2 && (j/4%16 < 7 || j == 92) {
				row[j] = 1 - 2*int8(j&1)
			}
		case 67:
			if j < 64 {
				row[j] = 1 - 2*int8(j&1)
			} else if j == 127 {
				row[j] = -1
			}
		case 68:
			if j == 0 || j == 63 || j == 64 || j == 127 {
				row[j] = 1 - 2*int8(j&1)
			}
		}
	}
}

func checkTritSkipRun(m int, half bool) bool {
	const rows = 70
	const guard = 0x341daa3d
	var src [8*rows + 2]uint32
	var right [130]uint32
	var work [1028]uint32
	var out [4*rows + 4]int32
	var want [4 * rows]int32
	var row [128]int8
	data := (*[32 * rows]byte)(unsafe.Pointer(&src[1]))
	b := (*[512]int8)(unsafe.Pointer(&right[1]))
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(85*j-11), int8(91-13*j)
	}
	groups, passes := 32, 1
	if half {
		groups, passes = 16, 2
	}
	n, split := 0, 0
	for pass := range passes {
		for i := range m {
			tritSkipSample(i, &row)
			if pass == 0 {
				for j, x := range row {
					for lane := range 4 {
						want[4*i+lane] += int32(x) * int32(b[4*j+lane])
					}
				}
			}
			n += tritSkipWrite(data[n:], row[64*pass:], groups)
		}
		if pass == 0 {
			split = n
		}
	}
	savedSrc, savedRight := src, right
	wp, dp := 1, 1
	if uintptr(unsafe.Pointer(&work[wp]))&7 != 0 {
		wp++
	}
	if uintptr(unsafe.Pointer(&out[dp]))&7 != 0 {
		dp++
	}
	for i := range work {
		work[i] = guard
	}
	for i := range out {
		out[i] = guard
	}
	words := 1024
	if half {
		words = 512
		tritMaskBuildHalfARM(&work[wp], &b[0])
		used := tritSkipFirstARM(&out[dp], &data[0], &work[wp], m)
		if used != split || used >= n {
			return false
		}
		tritMaskBuildHalfARM(&work[wp], &b[256])
		tritSkipLastARM(&out[dp], &data[used], &work[wp], m)
	} else {
		tritMaskBuildARM(&work[wp], &b[0])
		tritSkipScanARM(&out[dp], &data[0], &work[wp], m)
	}
	for i, x := range out {
		expect := int32(guard)
		if i >= dp && i < dp+4*m {
			expect = want[i-dp]
		}
		if x != expect {
			return false
		}
	}
	for i, x := range work {
		if (i < wp || i >= wp+words) && x != guard {
			return false
		}
	}
	return src == savedSrc && right == savedRight
}

// CheckTritSkipARM exercises the real computed jumps with no heap input.
func CheckTritSkipARM() bool {
	if !tritSkipChecked {
		for _, m := range [...]int{1, 16, 64, 67, 69, 70} {
			if !checkTritSkipRun(m, false) || !checkTritSkipRun(m, true) {
				return false
			}
		}
		tritSkipChecked = true
	}
	return true
}
