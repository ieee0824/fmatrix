//go:build arm.6 && armprobe && escapeprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

var tritEscapeChecked bool

// Exercise the two cursors, all widths, all distances, and chained copies
// with a table and oracle lane order independent of the scalar Go reader.
func checkTritEscapeRun(m int, parent bool) bool {
	a := make([]int8, 128*m)
	hints := make([]byte, 2*m)
	for i := range m {
		row := a[128*i : 128*i+128]
		if !parent {
			for n := range i {
				row[(127-37*n)&127] = int8(2*((i+n)&1) - 1)
			}
			continue
		}
		if i > 256 {
			copy(row, a[128*i-128:128*i])
			if i&1 == 0 {
				row[127] = -row[127]
			}
			hints[2*i] = 1
			continue
		}
		for j := range row {
			row[j] = -1
		}
		if i > 0 {
			binary.LittleEndian.PutUint16(hints[2*i:], uint16(i))
			for k := range (i - 1) % 31 {
				row[127-k/2]++
			}
		}
	}
	size := tritEscapePack(nil, a, m, hints)
	if size < m || size > 32*m {
		return false
	}
	storage := make([]uint32, (size+3)/4+2)
	for j := range storage {
		storage[j] = 0x7d7d7d7d
	}
	data := unsafe.Slice((*byte)(unsafe.Pointer(&storage[1])), size)
	if tritEscapePack(data, a, m, hints) != size {
		return false
	}
	before := append([]byte(nil), data...)
	var right [128]uint32
	b := (*[512]int8)(unsafe.Pointer(&right[0]))
	for j := range 128 {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(91*j+29), int8(17-35*j)
	}
	var work [516]uint32
	start := 1
	if uintptr(unsafe.Pointer(&work[start]))&7 != 0 {
		start++
	}
	tritTableARM(&work[start], &b[0], 1)
	saved := work
	out := make([]int32, 4*m+2)
	const guard = 0x7d31ac62
	for i := range out {
		out[i] = guard
	}
	tritEscapeARM(&out[1], &data[0], &work[start], size, m)
	if !bytes.Equal(before, data) || work != saved || out[0] != guard || out[4*m+1] != guard ||
		storage[0] != 0x7d7d7d7d || storage[len(storage)-1] != 0x7d7d7d7d {
		return false
	}
	for i := range m {
		var want [4]int32
		for j, x := range a[128*i : 128*i+128] {
			for k := range 4 {
				want[k] += int32(x) * int32(b[4*j+k])
			}
		}
		for k, v := range want {
			if out[1+4*i+k] != v {
				return false
			}
		}
	}
	return true
}

func CheckTritEscapeARM() bool {
	if !tritEscapeChecked {
		tritEscapeChecked = checkTritEscapeRun(1, false) && checkTritEscapeRun(1, true) &&
			checkTritEscapeRun(129, false) && checkTritEscapeRun(260, true)
	}
	return tritEscapeChecked
}
