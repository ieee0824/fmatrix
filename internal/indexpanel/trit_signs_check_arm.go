//go:build arm.6 && armprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var signsChecked bool

const signsGuard = 0x3b75e290

// Two constant rows, both alternations of extreme ranks, then every rank.
func signsTestBits(row, group, width int) int {
	mask := 1<<width - 1
	if row == 0 {
		return 0
	}
	if row == 1 {
		return mask
	}
	id := (row - 4 + 37*group) & mask
	if row == 2 || row == 3 {
		id = mask * ((row + group) & 1)
	}
	if width == 4 {
		return id
	}
	return id ^ (id >> 1)
}

func signsTestCell(b *[512]int8, start, width, positive, lane int) int32 {
	var v int32
	for j := range width {
		x := int32(b[4*(start+j)+lane])
		if positive&(1<<j) == 0 {
			x = -x
		}
		v += x
	}
	return v
}

func signsCheckMode(mode, phase int) bool {
	const rows = 132
	var aw [5*rows + 4]uint32
	var bw [132]uint32
	var w [1028]uint32
	var dst [4*rows + 4]int32
	var want [4 * rows]int32
	at, wp := 1+phase, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	data := (*[20 * rows]byte)(unsafe.Pointer(&aw[at]))
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range 128 {
		for l := range 4 {
			b[4*j+l] = int8(127 + 23*l + 47*j - 83*phase)
		}
		if phase == 0 {
			b[4*j], b[4*j+1] = -128, 127
		}
	}
	if mode < 2 {
		for i := range rows {
			for g := range 32 {
				sign := signsTestBits(i, g, 4)
				data[16*i+g/2] |= byte(sign) << uint((g&1)*4)
				for l := range 4 {
					want[4*i+l] += signsTestCell(b, 4*g, 4, sign, l)
				}
			}
		}
	} else {
		// A seven-column bank is an independent two-group path, even
		// in the four-group reader. Addresses here are local to the pair.
		for start := 0; start < 20; {
			width, n, col := 6, 4, 6*start
			if mode == 3 && start == 0 {
				n = 8
			}
			if start >= 12 {
				width, n, col = 7, 2, 72+7*(start-12)
			}
			cursor := 1 << width
			for i := range rows {
				for h := range n {
					g := 2 * h
					if g >= n {
						g = 2*n - 1 - g
					}
					sign := signsTestBits(i, start+g, width)
					id := 0
					for v := sign; v != 0; v >>= 1 {
						id ^= v
					}
					pos := (g << width) + id
					d := pos - cursor
					if h == 0 || h > n/2 {
						d = -d
					}
					if d < 1 || d > 255 {
						return false
					}
					data[i*20+start+h] = byte(d)
					cursor = pos
					for l := range 4 {
						want[i*4+l] += signsTestCell(b, col+g*width, width, sign, l)
					}
				}
			}
			start += n
		}
	}
	savedA, savedB := aw, bw
	for _, m := range [...]int{1, 2, 3, 4, 17, rows} {
		for i := range dst {
			dst[i] = signsGuard
		}
		for i := range w {
			w[i] = signsGuard
		}
		tritSignsARM(&dst[at], &data[0], &b[0], &w[wp], m, mode)
		if aw != savedA || bw != savedB {
			return false
		}
		for i, v := range dst {
			k := i - at
			expected := int32(signsGuard)
			if k >= 0 && k < 4*m {
				expected = want[k]
			}
			if v != expected {
				return false
			}
		}
		width := 4
		if mode >= 2 {
			width = 7
		}
		size := 512 << (mode & 1)
		begin := 128 - (size>>(width+1))*width
		for i, x := range w {
			k := i - wp
			if k < 0 || k >= size {
				if x != signsGuard {
					return false
				}
				continue
			}
			id := (k >> 1) & (1<<width - 1)
			if width == 7 {
				id ^= id >> 1
			}
			base := begin + (k>>(width+1))*width
			lo := signsTestCell(b, base, width, id, k&1)
			hi := signsTestCell(b, base, width, id, 2+k&1)
			if x != uint32(uint16(lo))|uint32(uint16(hi))<<16 {
				return false
			}
		}
	}
	return true
}

// CheckTritSignsARM verifies all four kernels on both possible word
// alignments and checks guards, untouched inputs and the complete final table.
func CheckTritSignsARM() bool {
	if !signsChecked {
		for mode := range 4 {
			if !signsCheckMode(mode, 0) || !signsCheckMode(mode, 1) {
				return false
			}
		}
		signsChecked = true
	}
	return true
}
