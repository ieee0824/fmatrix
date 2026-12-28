//go:build arm.6 && armprobe && bytebookprobe && bookprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var byteBookChecked bool

// Check every entry width in every list independently of the producer.
// Directly address slots 0, 255, 256 and 511. Distinct lanes and guards
// expose wrong bank switches, nibble shifts and output sign extensions.
func checkByteBookLayout(mode int) bool {
	var tab [1028]uint32
	off := 1
	if uintptr(unsafe.Pointer(&tab[off]))&7 != 0 {
		off++
	}
	for id := range 512 {
		for j := range 2 {
			a := int8(31*id + 49*j - 128)
			b := int8(119 - 13*id + 23*j)
			tab[off+2*id+j] = uint32(uint16(int16(a))) | uint32(uint16(int16(b)))<<16
		}
	}
	original := tab
	var storage [136]uint32
	data := (*[544]byte)(unsafe.Pointer(&storage[0]))
	lists := 1 << (mode&1 + mode>>1)
	for t := 0; t <= 128; t++ {
		for target := range lists {
			for i := range data {
				data[i] = 0xda
			}
			var got, want [10]int32
			got[0], got[9] = 41421, -73123
			want = got
			size := 2*lists + 2*t
			lo, hi := 4, 4+size
			for row := range 2 {
				for list := range lists {
					n := 0
					if list == (target+row)%lists {
						n = t
					}
					hi--
					whole := n &^ 3
					if n < 8 {
						whole = 0
						data[hi] = ^byte(n)
					} else {
						data[hi] = byte(131 - n)
					}
					for i := range n {
						id := byte(i*31 + row*255)
						if i < whole {
							data[lo] = id
							lo++
						} else {
							hi--
							data[hi] = id
						}
						pos := int(id)
						if mode&2 != 0 && (list == 1 || list == 2) {
							pos += 256
						}
						for k := range 4 {
							v := int32(int16(tab[off+2*pos+k%2] >> (16 * (k / 2))))
							if mode&1 != 0 && list < lists/2 {
								v = -v
							}
							want[1+4*row+k] += v
						}
					}
				}
			}
			if lo != hi {
				return false
			}
			before := storage
			tritByteBookARM(&got[1], &data[4], &tab[off], size, 2, mode)
			if got != want || tab != original || before != storage {
				return false
			}
		}
	}
	return true
}

func CheckTritByteBookARM() bool {
	if !byteBookChecked {
		for mode := range 4 {
			if !checkByteBookLayout(mode) {
				return false
			}
		}
		byteBookChecked = true
	}
	return true
}
