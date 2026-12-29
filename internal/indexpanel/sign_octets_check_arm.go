//go:build arm.6 && armprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Independent sign ranks and sums for direct calls to the raw kernel.
// Include every row-loop entry, with the guarded destination at offsets
// zero and four modulo eight. Byte positions do not depend on Go packing.
func checkOctetKernel(m, mode, phase int) bool {
	const rows = 517
	var aw [4*rows + 4]uint32
	var bw [132]uint32
	var w [2052]uint32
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
		widths := [5]int{8, 8, 8, 8, 0}
		last := mode == OctetJoin && pass == 3
		if last {
			widths = seamWidths
		}
		for i := range m {
			var word uint32
			col := 0
			for g, width := range widths {
				if width == 0 {
					break
				}
				mask := (1 << width) - 1
				rank := (i - 4 + g*19 + pass*11) & mask
				if i < 2 {
					rank = i * mask
				} else if i < 4 {
					rank = mask * ((i + g) & 1)
				}
				for k := range 4 {
					want[4*i+k] += signsTestCell(b, 32*pass+col, width, rank^(rank>>1), k)
				}
				if last && g%2 == 0 {
					rank = mask - rank
				}
				word |= uint32(rank) << col
				col += width
			}
			aw[at+pass*m+i] = word
		}
	}
	savedA, savedB := aw, bw
	signOctetsARM(&dst[at], &data[0], &b[0], &w[wp], m, mode)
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
	n := 1024
	if mode == OctetFull {
		n = 2048
	}
	for i, v := range w {
		if (i < wp || i >= wp+n) && v != signsGuard {
			return false
		}
	}
	// Inspect every surviving 8-bit Gray table in physical lane order.
	if mode != OctetJoin {
		col := 96
		if mode == OctetSplit || mode == OctetPairs {
			col = 112
		}
		for g := 0; g < n/512; g++ {
			for i := range 256 {
				for k := range 4 {
					y := signsTestCell(b, col+8*g, 8, i^(i>>1), k)
					x := w[wp+g*512+2*i+(k&1)]
					if int32(int16(x>>uint(16*(k/2)))) != y {
						return false
					}
				}
			}
		}
	}
	return true
}

func CheckSignOctetsARM() bool {
	for mode := range octetModes {
		for phase := range 2 {
			for _, m := range [...]int{1, 2, 3, 4, 5, 512, 513, 514, 515, 516, 517} {
				if mode != OctetFull && mode != OctetPairs && m < 512+phase {
					continue
				}
				if !checkOctetKernel(m, mode, phase) {
					return false
				}
			}
		}
	}
	return true
}
