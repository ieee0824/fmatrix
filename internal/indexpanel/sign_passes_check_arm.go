//go:build arm.6 && armprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Exercise the raw kernel with independently generated ranks, word
// alignments 0 and 4 (mod 8), a guarded table, and a guarded destination.
// Deliberately skip the Go packer and the fallback implementation.
func checkPassKernel(m, mode, phase int) bool {
	const rows = 68
	var aw [6*rows + 4]uint32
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
	at, wp := 1+phase, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	data := (*[24 * rows]byte)(unsafe.Pointer(&aw[at]))
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range b {
		b[j] = int8(93*j - 41*phase)
	}
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
	}
	for pass := range 2 {
		cursor := 32
		for i := range m {
			pos := 2*i + pass
			if mode%2 == 1 {
				pos = pass*m + i
			}
			var ids [12]int
			col, base := 0, 0
			for g := range 12 {
				width := 5
				if g%6 >= 4 {
					width = 6
				}
				mask := (1 << width) - 1
				rank := (i - 4 + 19*g + 11*pass) & mask
				if i < 2 {
					rank = mask * i
				} else if i < 4 {
					rank = mask * ((i + g) & 1)
				}
				ids[g] = base + rank
				if mode < 2 {
					for j := range width {
						bit := col + j
						data[8*pos+bit/8] |= byte(rank>>j&1) << uint(bit%8)
					}
				}
				for k := range 4 {
					want[4*i+k] += signsTestCell(b, 64*pass+col, width, rank^(rank>>1), k)
				}
				col += width
				base += 1 << width
			}
			if mode >= 2 {
				for j := range 12 {
					g := 2 * j
					if g >= 12 {
						g = 23 - g
					}
					d := ids[g] - cursor
					if d < 0 {
						d = -d
					}
					data[12*pos+j] = byte(d)
					cursor = ids[g]
				}
			}
		}
	}
	savedA, savedB := aw, bw
	signPassesARM(&dst[at], &data[0], &b[0], &w[wp], m, mode)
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
	// The second pass leaves two blocks. Their first 128 entries
	// represent four five-sign groups, the next 128 two six-sign groups.
	for i, v := range w {
		z := i - wp
		if z < 0 || z >= 1024 {
			if v != signsGuard {
				return false
			}
			continue
		}
		slot, col := (z/2)%256, 64+32*(z/512)
		width := 5
		if slot >= 128 {
			slot -= 128
			col += 20
			width = 6
		}
		col += width * (slot >> width)
		q := slot & ((1 << width) - 1)
		q ^= q >> 1
		lo := signsTestCell(b, col, width, q, z&1)
		hi := signsTestCell(b, col, width, q, 2+(z&1))
		if v != uint32(uint16(lo))|uint32(uint16(hi))<<16 {
			return false
		}
	}
	return true
}

func CheckSignPassesARM() bool {
	for mode := range 4 {
		for phase := range 2 {
			for _, m := range [...]int{1, 2, 3, 68} {
				if !checkPassKernel(m, mode, phase) {
					return false
				}
			}
		}
	}
	return true
}
