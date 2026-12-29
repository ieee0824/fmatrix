//go:build arm.6 && armprobe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Feed the raw kernel directly. Build 128 bits per row rank by rank,
// in a different traversal from both PackSignTrifold and the reader.
func checkTrifoldKernel(m, phase int) bool {
	const rows = 132
	var aw [4*rows + 4]uint32
	var bw [132]uint32
	var w [1022]uint32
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
	for i := range m {
		base := at + 4*i
		col := 0
		for pass := range 3 {
			pos := 0
			for g := range 7 {
				width := 6
				if g == 0 && pass < 2 {
					width++
				}
				mask := (1 << width) - 1
				rank := (i - 4 + 19*g + 11*pass) & mask
				if i < 2 {
					rank = mask * i
				} else if i < 4 {
					rank = mask * ((i + g) & 1)
				}
				for k := range 4 {
					want[4*i+k] += signsTestCell(b, col, width, rank^(rank>>1), k)
				}
				if g == 0 || g == 2 || g == 4 {
					rank ^= mask
				}
				for j := range width {
					bit := uint32((rank >> j) & 1)
					if pos < 32 {
						aw[base+pass] |= bit << ((pos + 3) & 31)
					} else {
						aw[base+3] |= bit << (11*pass + pos - 32)
					}
					pos++
				}
				col += width
			}
		}
	}
	savedA, savedB := aw, bw
	signTrifoldARM(&dst[at], &data[0], &b[0], &w[wp], m)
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
	// The 445 live slots belong to the last sweep. The other 64
	// retain G of sweep two, translated to the final value of F.
	for k := range 4 {
		var shift [7]int32
		for _, g := range [...]int{0, 2, 4} {
			col := 86 + 6*g
			shift[g+1] = signsTestCell(b, col, 6, 32, k) - signsTestCell(b, col+6, 6, 0, k)
			shift[6] -= shift[g+1]
		}
		for g, start := range [...]int{0, 63, 191, 254, 318, 381, 127, 445} {
			col, add := 86+6*g, int32(0)
			if g == 7 {
				col = 43 + 7 + 4*6
				add = signsTestCell(b, col-6, 6, 32, k) - signsTestCell(b, col, 6, 0, k)
			} else {
				add = shift[g]
			}
			for q := range 64 {
				expect := add + signsTestCell(b, col, 6, q^(q>>1), k)
				v := w[wp+2*(start+q)+(k&1)]
				if int32(int16(v>>uint(16*(k/2)))) != expect {
					return false
				}
			}
		}
	}
	for i, v := range w {
		if (i < wp || i >= wp+1018) && v != signsGuard {
			return false
		}
	}
	return true
}

func CheckSignTrifoldARM() bool {
	for phase := range 2 {
		for _, m := range [...]int{1, 2, 3, 4, 5, 6, 7, 8, 132} {
			if !checkTrifoldKernel(m, phase) {
				return false
			}
		}
	}
	return true
}
