//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

type emitFourCheckGroup struct{ width, count int }

var emitFourChecked bool

// CheckEmitFourARM constructs both streams independently of the planner.
// In addition to a complete stage, leave a nonempty future stage in the
// middle. A zero-width stage may consume no low bytes at all.
func CheckEmitFourARM() bool {
	if emitFourChecked {
		return true
	}
	var storage [516]uint32
	for i := range storage {
		x := int16((37*i+3*(i>>7)+7)&255) - 128
		y := int16((59*i+5*(i>>6)+5)&255) - 128
		storage[i] = uint32(uint16(x)) | uint32(uint16(y))<<16
	}
	at := 1
	if uintptr(unsafe.Pointer(&storage[at]))&7 != 0 {
		at++
	}
	tab := storage[at : at+512]
	original := storage
	dst := make([]int32, 4*16384+2)
	var groups [255]emitFourCheckGroup
	for i := range groups {
		groups[i] = emitFourCheckGroup{(73*i + 12) % 129, 1 + i%3}
	}
	if !checkEmitFourStage(groups[:129], 0, tab, dst) ||
		!checkEmitFourStage(groups[:], 34, tab, dst) {
		return false
	}
	for _, width := range [...]int{0, 1, 2, 3, 4, 5, 127, 128} {
		groups[0] = emitFourCheckGroup{width, 256}
		if !checkEmitFourStage(groups[:1], 0, tab, dst) ||
			!checkEmitFourStage(groups[:1], 6, tab, dst) {
			return false
		}
	}
	// Reserved tags return zero consumption without touching an output.
	for h := 129; h <= 255; h++ {
		tag := uint32(h << 8)
		var guard [4]int32
		lo, hi := emitFourARM(&guard[0], (*byte)(unsafe.Pointer(&tag)), &tab[0], 2, 1)
		if lo != 0 || hi != 0 || guard != [4]int32{} {
			return false
		}
	}
	if original != storage {
		return false
	}
	emitFourChecked = true
	return true
}

func checkEmitFourStage(groups []emitFourCheckGroup, middle int, tab []uint32, dst []int32) bool {
	low, high, rows := 0, 2*len(groups), 0
	for _, g := range groups {
		rows += g.count
		low += g.count * ((g.width + 3) &^ 3)
		if g.width != 1 && g.width != 2 {
			high += 2 * g.count
		}
	}
	raw := bytes.Repeat([]byte{0xa5}, low+middle+high+12)
	off := 4 + int(-uintptr(unsafe.Pointer(&raw[0]))&3)
	data := raw[off : off+low+middle+high]
	clear(data[:low])
	want := make([][4]int32, rows)
	// Scatter to the extremes first. Every tested short format visits
	// positions 0 and 16383 with its high-valued selectors.
	position := func(i int) int {
		if i&1 != 0 {
			return 16383 - i/2
		}
		return i / 2
	}
	lo, hi, row := 0, len(data), 0
	for _, g := range groups {
		t := g.width
		hi -= 2
		data[hi], data[hi+1] = byte(g.count-1), byte(128-t)
		for j := 0; j < g.count; j++ {
			pos := position(row)
			start := 256 - t
			if j >= 2 {
				start = 1 + (29*row+17)%(256-t)
			}
			idAt := lo + ((-t) & 3)
			if t == 1 || t == 2 {
				idAt = lo
				binary.LittleEndian.PutUint16(data[lo+2:], uint16(pos))
			} else {
				hi -= 2
				binary.LittleEndian.PutUint16(data[hi:], uint16(pos))
			}
			for q := -1; q < t; q++ {
				id := 0
				if q >= 0 {
					id = start + q
					data[idAt+q] = byte(id)
				}
				for k := range 4 {
					want[row][k] += int32(int16(tab[2*id+k/2] >> (16 * (k & 1))))
				}
			}
			lo += (t + 3) &^ 3
			row++
		}
	}
	if lo != low || hi != low+middle {
		return false
	}
	const guard = int32(0x51ad40fe)
	for i := range dst {
		dst[i] = guard
	}
	saved := append([]byte(nil), raw...)
	a, b := emitFourARM(&dst[1], &data[0], &tab[0], len(data), len(groups))
	if a != low || b != high || !bytes.Equal(raw, saved) {
		return false
	}
	for i, values := range want {
		base := 1 + 4*position(i)
		for k, x := range values {
			if dst[base+k] != x {
				return false
			}
			dst[base+k] = guard
		}
	}
	for _, x := range dst {
		if x != guard {
			return false
		}
	}
	return true
}
