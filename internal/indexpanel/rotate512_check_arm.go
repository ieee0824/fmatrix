//go:build arm.6 && armprobe && positionprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var rotate512Checked bool

// Compare the rotated entry to the scalar-checked P4 baseline. The
// first tile has 129 classes. The second pressures the largest repeat
// count. The last tile checks cursor convergence on one final row.
func CheckRotate512ARM() bool {
	if rotate512Checked {
		return true
	}
	if !CheckFour512ARM() {
		return false
	}
	var table [514]uint32
	off := 0
	if uintptr(unsafe.Pointer(&table[0]))&7 != 0 {
		off++
	}
	for j := range 512 {
		// Use high bits too. IDs differing by 128 must not alias.
		x := int16((j*23+97)&255) - 128
		y := int16((j*61+51+(j>>8)*79)&255) - 128
		table[off+j] = uint32(uint16(x)) | uint32(uint16(y))<<16
	}
	before := table
	words := make([]uint32, 513*34)
	src := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), 4*len(words))
	var expected, actual [4*513 + 2]int32
	for _, middle := range [...]int{4, 5, 6, 7, 128} {
		lo, hi := 0, len(src)
		put := func(v int) { hi--; src[hi] = byte(v) }
		rows := 0
		tile := func(first, last, n int) {
			put(last - first + 1)
			rank := 0
			for t := first; t <= last; t++ {
				count := n
				if first != last {
					count = 2
					if t < 2 {
						count = 1
					}
				}
				put(128 - t)
				put(count - 1)
				for j := 0; j < count; j++ {
					pos := (rank*97 + 11) & 255
					if n == 1 && first == last {
						pos = 0
					}
					rank++
					start := lo
					if t >= 3 {
						lo += (t + 3) &^ 3
						clear(src[start:lo])
						if t == 3 {
							src[start] = byte(pos)
						}
					}
					for k := 0; k < t; k++ {
						id := 1 + (254+rows*37+k*19)%255
						if t <= 2 {
							put(id)
						} else {
							src[lo-t+k] = byte(id)
						}
					}
					if t != 3 {
						put(pos)
					}
					rows++
				}
			}
		}
		tile(0, 128, 0)
		tile(middle, middle, 256)
		tile(127, 127, 1)
		if rows != 513 || hi < lo {
			return false
		}
		size := lo + copy(src[lo:], src[hi:])
		for j := range expected {
			expected[j] = 0x12567abc
			actual[j] = 0x2345abcd
		}
		pairsFourARM(&expected[1], &src[0], &table[off], size)
		pairsRotateARM(&actual[1], &src[0], &table[off], size)
		if table != before || actual[0] != 0x2345abcd || actual[len(actual)-1] != 0x2345abcd {
			return false
		}
		for j := 1; j < len(actual)-1; j++ {
			if actual[j] != expected[j] {
				return false
			}
		}
	}
	rotate512Checked = true
	return true
}
