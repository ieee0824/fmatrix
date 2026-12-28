//go:build arm.6 && armprobe && maskprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var tritMaskChecked bool

const tritMaskPoison = 0x73b5a42d

// Verify the actual table, independently of how the scan addresses it.
// In the half-table case the last sixteen groups must be left in memory.
func checkMaskTable(w *[1028]uint32, start int, b *[512]int8, first int) bool {
	for i, got := range w {
		if i < start || i >= start+(32-first)*32 {
			if got != tritMaskPoison {
				return false
			}
			continue
		}
		group := first + (i-start)/32
		mask := (i - start) / 2 & 15
		lane := (i - start) & 1
		var even, odd int32
		for j := range 4 {
			if mask&(1<<j) != 0 {
				k := 16*group + 4*j + lane
				even += int32(b[k])
				odd += int32(b[k+2])
			}
		}
		if got != uint32(uint16(even))|uint32(uint16(odd))<<16 {
			return false
		}
	}
	return true
}

// Every group takes all 81 valid masks, with distinct sequences for adjacent
// groups. The first three rows additionally force all positive, all negative,
// and all zero signs. Derive the scalar answer before packing the masks.
func checkMaskRun(phase int) bool {
	const rows = 84
	var aw [8*rows + 4]uint32
	var bw [132]uint32
	var w [1028]uint32
	var out [4*rows + 4]int32
	var expected [4 * rows]int32
	at, wp := 1+phase, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	a := (*[32 * rows]byte)(unsafe.Pointer(&aw[at]))
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range 128 {
		for lane := range 4 {
			b[4*j+lane] = int8((31+8*lane)*j + 19*lane - 128 + 73*phase)
		}
		if phase == 0 {
			b[4*j], b[4*j+1] = -128, 127
		}
	}
	for i := range rows {
		for g := range 32 {
			t := (i + 78 + 11*g) % 81
			for j := range 4 {
				s := t%3 - 1
				t /= 3
				if i < 3 {
					s = [3]int{1, -1, 0}[i]
				}
				for k := range 4 {
					expected[4*i+k] += int32(s) * int32(b[16*g+4*j+k])
				}
				if s > 0 {
					a[32*i+g] |= 1 << j
				} else if s < 0 {
					a[32*i+g] |= 16 << j
				}
			}
		}
	}
	savedA, savedB := aw, bw
	for i := range w {
		w[i] = tritMaskPoison
	}
	tritMaskBuildHalfARM(&w[wp], &b[256])
	if !checkMaskTable(&w, wp, b, 16) || bw != savedB {
		return false
	}
	for _, m := range [...]int{1, 2, 3, 17, rows - 1, rows} {
		for _, first := range [...]int{0, 16} {
			for i := range w {
				w[i] = tritMaskPoison
			}
			for i := range out {
				out[i] = tritMaskPoison
			}
			if first == 0 {
				tritMaskBuildARM(&w[wp], &b[0])
				if !checkMaskTable(&w, wp, b, first) {
					return false
				}
				tritMaskScanARM(&out[at], &a[0], &w[wp], m)
			} else {
				tritMaskHalfARM(&out[at], &a[0], &b[0], &w[wp], m)
			}
			if !checkMaskTable(&w, wp, b, first) || aw != savedA || bw != savedB {
				return false
			}
			for i, got := range out {
				want := int32(tritMaskPoison)
				if i >= at && i < at+4*m {
					want = expected[i-at]
				}
				if got != want {
					return false
				}
			}
		}
	}
	return true
}

func CheckTritMaskARM() bool {
	if !tritMaskChecked {
		tritMaskChecked = checkMaskRun(0) && checkMaskRun(1)
	}
	return tritMaskChecked
}
