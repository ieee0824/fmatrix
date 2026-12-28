//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

var fourTopChecked bool

// CheckFourTopARM uses an independent writer. Each tile is visited
// from longest to shortest and each group in reverse output order.
func CheckFourTopARM() bool {
	if fourTopChecked {
		return true
	}
	var storage [516]uint32
	at := 1
	if uintptr(unsafe.Pointer(&storage[at]))&7 != 0 {
		at++
	}
	for i := range storage {
		x := int16((i*37+7)&255) - 128
		y := int16((i*59+5)&255) - 128
		storage[i] = uint32(uint16(x)) | uint32(uint16(y))<<16
	}
	tab := storage[at : at+512]
	original := storage
	var widths [256 + 129]byte
	for i := range widths {
		widths[i] = byte((73*i + 12) % 129)
	}
	if !checkFourTopRows(widths[:], tab) {
		return false
	}
	// All position bytes, including 255, in each possible location.
	for _, t := range [...]byte{0, 1, 2, 3, 4, 5} {
		for i := range 256 {
			widths[i] = t
		}
		if !checkFourTopRows(widths[:256], tab) {
			return false
		}
	}
	var invalid uint32
	var guard [4]int32
	for h := 129; h <= 255; h++ {
		invalid = 1<<16 | uint32(h)<<8
		pairsFourTopARM(&guard[0], (*byte)(unsafe.Pointer(&invalid)), &tab[0], 3)
		if guard != [4]int32{} {
			return false
		}
	}
	if storage != original {
		return false
	}
	fourTopChecked = true
	return true
}

func checkFourTopRows(widths []byte, tab []uint32) bool {
	m := len(widths)
	raw := make([]byte, 129*m+259*((m+255)/256)+12)
	off := 4 + int(-uintptr(unsafe.Pointer(&raw[0]))&3)
	data := raw[off : len(raw)-4]
	lo, hi := 0, len(data)
	want := make([]int32, 4*m)
	for base := 0; base < m; base += 256 {
		tile := widths[base:min(m, base+256)]
		var counts [129]int
		for _, width := range tile {
			counts[width]++
		}
		hi--
		mark := hi
		for t := 128; t >= 0; t-- {
			if counts[t] == 0 {
				continue
			}
			data[mark]++
			hi -= 2
			data[hi], data[hi+1] = byte(counts[t]-1), byte(128-t)
			for pos := len(tile) - 1; pos >= 0; pos-- {
				if int(tile[pos]) != t {
					continue
				}
				i := base + pos
				var ids [128]byte
				for j := -1; j < t; j++ {
					id := 0
					if j >= 0 {
						id = 1 + (254+29*i+13*j)%255
						ids[j] = byte(id)
					}
					for k := range 4 {
						want[4*i+k] += int32(int16(tab[2*id+k/2] >> (16 * (k & 1))))
					}
				}
				switch t {
				case 1, 2:
					word := uint32(pos)<<24 | uint32(ids[t-1])<<9
					if t == 2 {
						word |= uint32(ids[0])
					}
					binary.LittleEndian.PutUint32(data[lo:], word)
					lo += 4
				case 3:
					data[lo] = byte(pos)
					copy(data[lo+1:], ids[:3])
					lo += 4
				default:
					hi--
					data[hi] = byte(pos)
					lo += (t + 3) &^ 3
					copy(data[lo-t:], ids[:t])
				}
			}
		}
	}
	if lo > hi {
		return false
	}
	size := lo + copy(data[lo:], data[hi:])
	raw[off-1], raw[off+size] = 0xa5, 0x5a
	saved := append([]byte(nil), raw...)
	got := make([]int32, 4*m+2)
	for j := range got {
		got[j] = 0x12345abc
	}
	pairsFourTopARM(&got[1], &data[0], &tab[0], size)
	if got[0] != 0x12345abc || got[len(got)-1] != 0x12345abc || !bytes.Equal(raw, saved) {
		return false
	}
	for i, v := range want {
		if got[i+1] != v {
			return false
		}
	}
	return true
}
