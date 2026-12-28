//go:build arm.6 && armprobe && positionprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var rotate3Checked bool

// CheckRotate3_512ARM verifies the PairsTop control and the rotated entry
// against an independently accumulated int32 result for all 129 widths.
func CheckRotate3_512ARM() bool {
	if rotate3Checked {
		return true
	}
	var table [1026]uint32
	off := 0
	if uintptr(unsafe.Pointer(&table[0]))&7 != 0 {
		off++
	}
	for j := range 1024 {
		// The first lane distinguishes low bytes. The second also
		// sees the page, so IDs differing by 128 or 256 cannot alias.
		x := int16((j*89+13)&255) - 128
		y := int16((j*57+31+(j>>8)*61)&255) - 128
		table[off+j] = uint32(uint16(x)) | uint32(uint16(y))<<16
	}
	before := table
	const rows = 513
	words := make([]uint32, rows*44)
	src := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), 4*len(words))
	var want [rows * 4]int32
	var got [rows*4 + 2]int32
	for _, middle := range [...]int{0, 1, 2, 3, 4, 5, 127, 128} {
		clear(want[:])
		clear(words)
		lo, hi := 0, len(src)
		put := func(v int) { hi--; src[hi] = byte(v) }
		for page := 0; page < 3; page++ {
			first, last := 0, 128
			if page == 1 {
				first, last = middle, middle
			}
			if page == 2 {
				first, last = 126, 126
			}
			put(last - first + 1)
			rank := 0
			for t := first; t <= last; t++ {
				count := 2
				if t < 2 {
					count = 1
				}
				if page == 1 {
					count = 256
				}
				if page == 2 {
					count = 1
				}
				tag := 171
				if t != 0 {
					tag = 4*(42-(t-1)/3) + 2 - (t-1)%3
				}
				put(tag)
				put(count - 1)
				for range count {
					pos := 255 - rank
					if page == 2 {
						pos = 0
					}
					row := page*256 + pos
					rank++
					pad := (3 - t%3) % 3
					if t == 1 || t == 2 {
						words[lo] = uint32(pos) << 24
						pad = 2 - t
					} else {
						put(pos)
					}
					for j := -1; j < t; j++ {
						id := 0
						if j >= 0 {
							id = 1 + (510+row*37+19*j)%511
							slot := pad + j
							words[lo+slot/3] |= uint32(id) << uint(9*(slot%3))
						}
						for lane := range 4 {
							value := table[off+2*id+lane/2]
							want[4*row+lane] += int32(int16(value >> uint(16*(lane&1))))
						}
					}
					lo += (t + 2) / 3
				}
			}
		}
		if 4*lo > hi {
			return false
		}
		size := 4*lo + copy(src[4*lo:], src[hi:])
		for _, rot := range [2]bool{false, true} {
			for j := range got {
				got[j] = 0x54782abc
			}
			if rot {
				pairsRotate3ARM(&got[1], &src[0], &table[off], size)
			} else {
				pairsTopARM(&got[1], &src[0], &table[off], size)
			}
			if got[0] != 0x54782abc || got[len(got)-1] != 0x54782abc || table != before {
				return false
			}
			for j, x := range want {
				if got[j+1] != x {
					return false
				}
			}
		}
	}
	// Width 129, the unused fourth slot and unknown short tags.
	for h := 0; h < 256; h++ {
		if h > 0 && h <= 171 && (h >= 169 || h%4 != 3) {
			continue
		}
		src[0], src[1], src[2] = 0, byte(h), 1
		var guard [4]int32
		pairsRotate3ARM(&guard[0], &src[0], &table[off], 3)
		if guard != [4]int32{} {
			return false
		}
	}
	rotate3Checked = true
	return true
}
