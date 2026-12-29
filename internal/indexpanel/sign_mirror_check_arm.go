//go:build arm.6 && armprobe && signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Independent sign ranks and sums for direct calls to the raw kernel.
// Include every row-loop entry, with the guarded destination at offsets
// zero and four modulo eight. Byte positions do not depend on Go packing.
func checkMirrorKernel(m, phase int) bool {
	const rows = 260
	var aw [4*rows + 4]uint32
	var bw [132]uint32
	var w [1028]uint32
	var dst [4*rows + 4]int32
	var want [4 * rows]int32
	for i := range w {
		w[i] = signsGuard
	}
	for i := range dst {
		dst[i] = signsGuard
	}
	at, wp := 1, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	if uintptr(unsafe.Pointer(&dst[at]))&7 != 0 {
		at++
	}
	at += phase
	data := (*[16 * rows]byte)(unsafe.Pointer(&aw[at]))
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range b {
		b[j] = int8(j*93 - phase*41)
	}
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
	}
	for pass := range 4 {
		for i := range m {
			var word uint32
			for g := range 4 {
				r := (i - 4 + g*19 + pass*11) & 255
				if i < 4 {
					r = 127*(i&1) + 128*(i>>1)
				}
				x := r & 127
				bits := x ^ (x >> 1)
				if r&128 != 0 {
					bits ^= 255
				}
				for k := range 4 {
					want[4*i+k] += signsTestCell(b, 32*pass+8*g, 8, bits, k)
				}
				word |= uint32(r) << uint(8*g)
			}
			aw[at+pass*m+i] = word
		}
	}
	savedA, savedB := aw, bw
	signMirrorARM(&dst[at], &data[0], &b[0], &w[wp], m)
	if savedA != aw || savedB != bw {
		return false
	}
	for i, v := range dst {
		j := i - at
		expected := int32(signsGuard)
		if j >= 0 && j < m*4 {
			expected = want[j]
		}
		if v != expected {
			return false
		}
	}
	for i, v := range w {
		if (i < wp || i >= wp+1024) && v != signsGuard {
			return false
		}
	}
	for g := range 4 {
		for i := range 128 {
			for k := range 4 {
				y := signsTestCell(b, 96+8*g, 8, i^(i>>1), k)
				x := w[wp+g*256+2*i+(k&1)]
				if int32(int16(x>>uint(16*(k/2)))) != y {
					return false
				}
			}
		}
	}
	return true
}

func CheckSignMirrorARM() bool {
	for phase := range 2 {
		for _, m := range [...]int{1, 2, 3, 4, 5, 127, 128, 129, 259, 260} {
			if !checkMirrorKernel(m, phase) {
				return false
			}
		}
	}
	return true
}
