//go:build arm.6 && armprobe && tritprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

var tritSplitChecked bool

type tritSplitLengths struct {
	u, v int // negative, positive
}

const tritSplitGuard int32 = 0x643abe19

// Build the stream and an int32 oracle directly from natural-order lanes.
// Selectors go forward and the skip bytes go backward. The first nonempty
// row starts at the last slot, then wraps to slot 0.
func checkTritSplitRows(tab []uint32, values [][4]int32, rows []tritSplitLengths, skew int) bool {
	m := len(rows)
	size := 2 * m
	for _, r := range rows {
		size += 2 * (r.v + r.u)
	}
	backing := make([]byte, size+16)
	for i := range backing {
		backing[i] = 0xfd
	}
	start := 4 + int(-uintptr(unsafe.Pointer(&backing[0]))&3) + skew
	src := backing[start : start+size]
	want := make([][4]int32, m)
	lo, hi := 0, size
	at := len(values) - 1
	for i, r := range rows {
		hi -= 2
		src[hi+1], src[hi] = byte(128-r.v), byte(128-r.u)
		for j := 0; j < r.v+r.u; j++ {
			binary.LittleEndian.PutUint16(src[lo:], uint16(at*8))
			lo += 2
			for lane, x := range values[at] {
				if j >= r.v {
					x = -x
				}
				want[i][lane] += x
				if want[i][lane] < -32768 || want[i][lane] > 32767 {
					return false
				}
			}
			at++
			if at == len(values) {
				at = 0
			}
		}
	}
	if lo != hi {
		return false
	}
	copyOfSrc := append([]byte(nil), backing...)
	dst := make([]int32, 4*m+2)
	dst[0], dst[len(dst)-1] = tritSplitGuard, tritSplitGuard
	for i := 1; i < len(dst)-1; i++ {
		dst[i] = tritSplitGuard
	}
	tritSplitARM(&dst[1], &src[0], &tab[0], size, m)
	if !bytes.Equal(copyOfSrc, backing) || dst[0] != tritSplitGuard || dst[len(dst)-1] != tritSplitGuard {
		return false
	}
	for i, row := range want {
		for j, v := range row {
			if dst[1+4*i+j] != v {
				return false
			}
		}
	}
	return true
}

func tritSplitTestTable(tab []uint32, values [][4]int32) {
	for i, x := range values {
		tab[2*i] = uint32(uint16(x[0])) | uint32(uint16(x[2]))<<16
		tab[2*i+1] = uint32(uint16(x[1])) | uint32(uint16(x[3]))<<16
	}
}

// CheckTritSplitARM covers both 129-way branches, a halfword-skewed
// source, slot zero, the maximum offsets and a negative endpoint at -32768.
func CheckTritSplitARM() bool {
	if tritSplitChecked {
		return true
	}
	var storage [1028]uint32
	start := 1
	if uintptr(unsafe.Pointer(&storage[start]))&7 != 0 {
		start++
	}
	tab := storage[start : start+1024]
	var values [512][4]int32
	for i := range values {
		// The low eight bits cycle over all signed bytes. The second
		// half is distinct from the first, including at offsets 2040/4088.
		values[i] = [4]int32{
			int32(int8(i*13 + 11)), int32(int8(i*37 + 87)),
			int32(int8(i*41 + i/256 + 13)), int32(int8(i*67 + i/128 + 23)),
		}
	}
	values[0] = [4]int32{-128, 127, -1, 0}
	tritSplitTestTable(tab, values[:])
	saved := storage
	var rows [131]tritSplitLengths
	for i := 0; i <= 128; i++ {
		rows[i] = tritSplitLengths{i, 128 - i}
	}
	rows[129] = tritSplitLengths{128, 128}
	rows[130] = tritSplitLengths{0, 0}
	for _, d := range []int{128, 256, 512} {
		if !checkTritSplitRows(tab[:2*d], values[:d], rows[:], 2) ||
			!checkTritSplitRows(tab[:2*d], values[:d], []tritSplitLengths{
				{0, 0}, {0, 2}, {1, 0}, {0, 1}, {3, 5}, {7, 0},
			}, 0) || storage != saved {
			return false
		}
	}
	// Adjacent repeated ID 0 and the exact endpoints on promotion.
	for _, test := range []struct {
		x [4]int32
		r tritSplitLengths
	}{
		{[4]int32{-256, 255, -1, 1}, tritSplitLengths{0, 128}},
		{[4]int32{256, -255, 1, -1}, tritSplitLengths{128, 0}},
		{[4]int32{-32768, 32767, 1, -2}, tritSplitLengths{0, 1}},
		{[4]int32{-128, 127, 7, -3}, tritSplitLengths{2, 1}},
	} {
		x := [][4]int32{test.x}
		tritSplitTestTable(tab, x)
		saved = storage
		if !checkTritSplitRows(tab[:2], x, []tritSplitLengths{test.r}, 2) || storage != saved {
			return false
		}
	}
	// A bad skip on either side must return before reading even one
	// offset. The other skip asks for all 128 selectors, none provided.
	var dst [4]int32
	for i := range dst {
		dst[i] = tritSplitGuard
	}
	for bad := 129; bad <= 255; bad++ {
		for _, v := range []uint16{uint16(bad), uint16(bad << 8)} {
			header := v
			tritSplitARM(&dst[0], (*byte)(unsafe.Pointer(&header)), &tab[0], 2, 1)
			if header != v || storage != saved {
				return false
			}
			for _, x := range dst {
				if x != tritSplitGuard {
					return false
				}
			}
		}
	}
	tritSplitChecked = true
	return true
}
