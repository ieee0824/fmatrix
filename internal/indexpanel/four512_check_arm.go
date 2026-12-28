//go:build arm.6 && armprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"unsafe"
)

var four512Checked bool

// CheckFour512ARM drives every legal entry in a mixed tile and again
// in a short final tile. It does not call the production packer.
func CheckFour512ARM() bool {
	if four512Checked {
		return true
	}
	// Reserve a guard word on either side, including after aligning.
	var backing [516]uint32
	offset := 1
	if uintptr(unsafe.Pointer(&backing[offset]))&7 != 0 {
		offset++
	}
	table := backing[offset : offset+512]
	for i := range backing {
		backing[i] = 0x93571820
	}
	for i := range 256 {
		for pair := range 2 {
			// Four distinct signed lanes, including -128, 127 and
			// a nonzero initial value. ID 255 is a normal table entry.
			a := int16((i*37+pair*59+139)&255) - 128
			b := int16((i*89+pair*83+9)&255) - 128
			table[2*i+pair] = uint32(uint16(a)) | uint32(uint16(b))<<16
		}
	}
	original := backing
	widths := make([]byte, 256*2+129)
	for i := range widths {
		widths[i] = byte((i*73 + 13) % 129)
	}
	if !checkFour512Rows(widths, table) {
		return false
	}
	// Count minus one is 255. Every position byte, including 255,
	// is used by both the embedded and the separate position paths.
	for _, w := range []byte{0, 1, 2, 3, 4, 5, 7, 127, 128} {
		for i := range 256 {
			widths[i] = w
		}
		if !checkFour512Rows(widths[:256], table) {
			return false
		}
	}
	// The dispatch must reject every out-of-range group code before
	// an indirect jump. This is not a validator for arbitrary streams.
	var wrong [1]uint32
	bad := (*[4]byte)(unsafe.Pointer(&wrong[0]))
	var guard [4]int32
	// A single header and count and an empty low end are sufficient
	// for this explicit invalid-code path.
	for h := 129; h <= 255; h++ {
		bad[0], bad[1], bad[2] = 0, byte(h), 1
		pairsFourARM(&guard[0], &bad[0], &table[0], 3)
		if guard != [4]int32{} {
			return false
		}
	}
	if original != backing {
		return false
	}
	four512Checked = true
	return true
}

func checkFour512Rows(widths []byte, table []uint32) bool {
	m := len(widths)
	size := 0
	for start := 0; start < m; start += 256 {
		size++
		var seen [129]bool
		for _, w := range widths[start:min(start+256, m)] {
			if !seen[w] {
				size += 2
				seen[w] = true
			}
			switch w {
			case 0, 1, 2:
				size += int(w) + 1
			case 3:
				size += 4
			default:
				size += 1 + (int(w)+3)&^3
			}
		}
	}
	raw := make([]byte, size+11)
	for i := range raw {
		raw[i] = 0xb5
	}
	offset := 4 + int((-uintptr(unsafe.Pointer(&raw[0])))&3)
	stream := raw[offset : offset+size]
	clear(stream)
	lo, hi := 0, size
	push := func(v int) { hi--; stream[hi] = byte(v) }
	want := make([]int32, 4*m)
	for start := 0; start < m; start += 256 {
		var counts [129]int
		groups := 0
		tile := widths[start:min(start+256, m)]
		for _, w := range tile {
			if counts[w] == 0 {
				groups++
			}
			counts[w]++
		}
		push(groups)
		for w, count := range counts {
			if count == 0 {
				continue
			}
			push(128 - w)
			push(count - 1)
			for pos, t := range tile {
				if int(t) != w {
					continue
				}
				row := start + pos
				at := lo
				if w >= 3 {
					if w == 3 {
						stream[lo] = byte(pos)
					}
					lo += (w + 3) &^ 3
					at = lo - w
				}
				for j := -1; j < w; j++ {
					id := 0
					if j >= 0 {
						id = 1 + (254+29*row+13*j)%255
						if w < 3 {
							push(id)
						} else {
							stream[at+j] = byte(id)
						}
					}
					for lane := range 4 {
						x := table[2*id+lane/2]
						want[4*row+lane] += int32(int16(x >> uint((lane&1)*16)))
					}
				}
				if w != 3 {
					push(pos)
				}
			}
		}
	}
	if lo != hi {
		return false
	}
	before := append([]byte(nil), raw...)
	got := make([]int32, 4*m+2)
	for i := range got {
		got[i] = 0x12345abc
	}
	pairsFourARM(&got[1], &stream[0], &table[0], size)
	if got[0] != 0x12345abc || got[len(got)-1] != 0x12345abc || !bytes.Equal(before, raw) {
		return false
	}
	for i, x := range want {
		if got[1+i] != x {
			return false
		}
	}
	return true
}
