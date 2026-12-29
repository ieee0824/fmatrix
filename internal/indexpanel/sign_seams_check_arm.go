//go:build arm.6 && armprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Exercise the raw kernel with independently generated ranks, word
// alignments 0 and 4 (mod 8), a guarded table, and a guarded destination.
// Deliberately skip the Go packer and the fallback implementation.
func checkSeamsKernel(m, mode, phase int) bool {
	const rows = 132
	var aw [4*rows + 4]uint32
	var bw [132]uint32
	var w [900]uint32
	var dst [4*rows + 4]int32
	var want [4 * rows]int32
	for i := range w {
		w[i] = signsGuard
	}
	for i := range dst {
		dst[i] = signsGuard
	}
	at, wp := 1+phase, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	data := (*[16 * rows]byte)(unsafe.Pointer(&aw[at]))
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range b {
		b[j] = int8(93*j - 41*phase)
	}
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
	}

	for pass := range 4 {
		for i := range m {
			word := uint32(0)
			col := 0
			for g, width := range [...]int{7, 7, 6, 6, 6} {
				mask := (1 << width) - 1
				rank := (i - 4 + 19*g + 11*pass) & mask
				if i < 2 {
					rank = mask * i
				} else if i < 4 {
					rank = mask * ((i + g) & 1)
				}
				for k := range 4 {
					want[4*i+k] += signsTestCell(b, 32*pass+col, width, rank^(rank>>1), k)
				}
				if g%2 == 0 {
					rank = mask - rank
				}
				word |= uint32(rank) << col
				col += width
			}
			aw[at+pass*m+i] = word
		}
	}
	savedA, savedB := aw, bw
	signSeamsARM(&dst[at], &data[0], &b[0], &w[wp], m, mode)
	if savedA != aw || savedB != bw {
		return false
	}
	for i, v := range dst {
		k := i - at
		value := int32(signsGuard)
		if k >= 0 && k < 4*m {
			value = want[k]
		}
		if v != value {
			return false
		}
	}

	// Compare each slot of all five final tables, including both
	// descriptions of each common endpoint, in physical lane order.
	base, col := 0, 96
	for g, width := range [...]int{7, 7, 6, 6, 6} {
		if mode >= 3 && (g == 1 || g == 3) {
			base--
		}
		for k := range 4 {
			var shift int32
			if mode >= 3 {
				ab := signsTestCell(b, 96, 7, 64, k) - signsTestCell(b, 103, 7, 0, k)
				cd := signsTestCell(b, 110, 6, 32, k) - signsTestCell(b, 116, 6, 0, k)
				shift = [5]int32{0, ab, 0, cd, -ab - cd}[g]
			}
			for q := range 1 << width {
				want := shift + signsTestCell(b, col, width, q^(q>>1), k)
				v := w[wp+2*(base+q)+(k&1)]
				if int32(int16(v>>uint(16*(k/2)))) != want {
					return false
				}
			}
		}
		col += width
		base += 1 << width
	}
	for i, v := range w {
		if (i < wp || i >= wp+2*base) && v != signsGuard {
			return false
		}
	}
	return true
}

func CheckSignSeamsARM() bool {
	for mode := range 6 {
		for phase := range 2 {
			for _, m := range [...]int{1, 2, 3, 4, 5, 6, 7, 8, 132} {
				if !checkSeamsKernel(m, mode, phase) {
					return false
				}
			}
		}
	}
	return true
}
