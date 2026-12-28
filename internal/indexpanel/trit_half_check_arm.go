//go:build arm.6 && armprobe && tritprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

var tritHalfChecked bool

type tritHalfCase struct {
	width, back int
}

// Use an independent scalar reference, including the lane order and signed
// widening of -128. The two-slot table encodes a sign reversal as consecutive
// identical offsets. The four-slot table encodes it as a single doubled term.
func checkTritHalfRows(plan []tritHalfCase, slots, skew int, ref bool) bool {
	var b [128][4]int32
	var storage [1028]uint32
	start := 1
	if uintptr(unsafe.Pointer(&storage[start]))&7 != 0 {
		start++
	}
	tab := storage[start : start+256*slots]
	for j := range b {
		b[j] = [4]int32{int32(int8(19*j + 11)), int32(int8(27*j - 31)), -128, 127}
		for a, factor := range [4]int32{1, -1, 2, -2} {
			if a >= slots {
				break
			}
			for k := range 2 {
				lo, hi := b[j][k]*factor, b[j][k+2]*factor
				tab[2*(slots*j+a)+k] = uint32(uint16(lo)) | uint32(uint16(hi))<<16
			}
		}
	}
	original := storage
	size := len(plan)
	for _, q := range plan {
		size += 2 * q.width
		if q.back != 0 {
			size++
		}
	}
	raw := make([]byte, size+12)
	for i := range raw {
		raw[i] = 0xa9
	}
	at := 4 + int(-uintptr(unsafe.Pointer(&raw[0]))&3) + skew
	src := raw[at : at+size]
	lo, hi := 0, len(src)
	rows := make([][128]int8, len(plan))
	for i, q := range plan {
		hi--
		src[hi] = byte(128 - q.width)
		if q.back != 0 {
			if !ref || q.back > 256 || q.back > i || q.width > 126 {
				return false
			}
			rows[i] = rows[i-q.back]
			src[hi] = byte(255 - q.width)
			hi--
			src[hi] = byte(q.back - 1)
		}
		// Walk 127..0, starting with the highest addressable slot
		// on negative rows and on a doubled negative update.
		for j, left := 127, q.width; left != 0; j-- {
			x := rows[i][j]
			sign, id := int8(1), slots*j
			if x > 0 || (x == 0 && i&1 != 0) {
				sign = -1
				id++
			}
			if x != 0 && slots == 4 {
				id += 2
				rows[i][j] += sign
			} else if x != 0 && left >= 2 {
				binary.LittleEndian.PutUint16(src[lo:], uint16(id*8))
				lo += 2
				left--
				rows[i][j] += sign
			}
			binary.LittleEndian.PutUint16(src[lo:], uint16(id*8))
			lo += 2
			left--
			rows[i][j] += sign
		}
	}
	if lo != hi {
		return false
	}
	saved := append([]byte(nil), raw...)
	dst := make([]int32, 4*len(plan)+2)
	const guard int32 = 0x17fa321b
	for i := range dst {
		dst[i] = guard
	}
	if ref {
		tritRefARM(&dst[1], &src[0], &tab[0], size, len(plan))
	} else {
		tritHalfARM(&dst[1], &src[0], &tab[0], size, len(plan))
	}
	if storage != original || !bytes.Equal(raw, saved) || dst[0] != guard || dst[len(dst)-1] != guard {
		return false
	}
	for i, row := range rows {
		var want [4]int32
		for j, x := range row {
			if x < -1 || x > 1 {
				return false
			}
			for k, y := range b[j] {
				want[k] += int32(x) * y
			}
		}
		for k, v := range want {
			if dst[1+4*i+k] != v {
				return false
			}
		}
	}
	return true
}

// CheckTritHalfARM exercises the two low-cursor alignments, all literal
// widths, every reference tag and byte distance, chains and empty rows.
func CheckTritHalfARM() bool {
	if tritHalfChecked {
		return true
	}
	var direct [129]tritHalfCase
	for i := range direct {
		direct[i] = tritHalfCase{128 - i, 0}
	}
	var parents [257]tritHalfCase
	parents[0] = tritHalfCase{128, 0}
	for i := 1; i <= 256; i++ {
		parents[i] = tritHalfCase{(i - 1) % 127, i}
	}
	chain := []tritHalfCase{
		{0, 0}, {128, 0}, {126, 1}, {1, 1}, {0, 1}, {126, 3},
		{1, 6}, {0, 5}, {128, 0}, {1, 1}, {0, 9},
	}
	for _, slots := range []int{2, 4} {
		for _, skew := range []int{0, 2} {
			for _, ref := range []bool{false, true} {
				for _, plan := range [][]tritHalfCase{direct[:], direct[128:], direct[127:128], direct[:1]} {
					if !checkTritHalfRows(plan, slots, skew, ref) {
						return false
					}
				}
			}
			if !checkTritHalfRows(parents[:], slots, skew, true) ||
				!checkTritHalfRows(chain, slots, skew, true) {
				return false
			}
		}
	}
	tritHalfChecked = true
	return true
}
