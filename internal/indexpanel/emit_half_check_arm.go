//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

var emitHalfChecked bool

const emitHalfGuard int32 = 0x7135cdea

type emitHalfTestGroup struct {
	width, rows int
}

// The stage handles positions 0, 16383, 16382, ... and leaves most of the
// destination untouched. Middle bytes stand for any later stages, including
// a possible alignment halfword. The scanner must not include them in lo.
func checkEmitHalfStage(dst []int32, tab []uint32, groups []emitHalfTestGroup, middle, skew int) bool {
	m, terms := 0, 0
	for _, g := range groups {
		m += g.rows
		terms += g.rows * g.width
	}
	size := 2*(terms+m+len(groups)) + middle
	raw := make([]byte, size+12)
	start := 4 + int(-uintptr(unsafe.Pointer(&raw[0]))&3) + skew
	src := raw[start : start+size]
	for i := range raw {
		raw[i] = 0xff
	}
	want := make([][4]int32, m)
	lo, hi, i := 0, size, 0
	limit := len(tab)/2 - 1
	// First offset addresses the very last slot. Consecutive IDs cycle
	// through all slots, except the common origin at physical slot 0.
	id := limit
	for _, g := range groups {
		hi -= 2
		src[hi], src[hi+1] = byte(g.rows-1), byte(g.width)
		for range g.rows {
			hi -= 2
			binary.LittleEndian.PutUint16(src[hi:], uint16((-i)&16383))
			var sum [4]uint16
			for j := -1; j < g.width; j++ {
				at := 0
				if j >= 0 {
					at = id
					binary.LittleEndian.PutUint16(src[lo:], uint16(8*at))
					lo += 2
					id++
					if id > limit {
						id = 1
					}
				}
				for lane := range sum {
					sum[lane] += uint16(tab[2*at+lane/2] >> (16 * (lane & 1)))
				}
			}
			for lane, x := range sum {
				want[i][lane] = int32(int16(x))
			}
			i++
		}
	}
	if hi-lo != middle || i != m {
		return false
	}
	saved := append([]byte(nil), raw...)
	gotLo, gotHi := emitHalfARM(&dst[1], &src[0], &tab[0], size, len(groups))
	if gotLo != lo || gotHi != size-hi || !bytes.Equal(raw, saved) {
		return false
	}
	for j, row := range want {
		pos := 0
		if j != 0 {
			pos = 16384 - j
		}
		for lane, x := range row {
			p := 1 + 4*pos + lane
			if dst[p] != x {
				return false
			}
			dst[p] = emitHalfGuard
		}
	}
	for _, v := range dst {
		if v != emitHalfGuard {
			return false
		}
	}
	return true
}

// CheckEmitHalfARM exercises zero-width groups, all entry points, an
// unrounded final selector, future stages, and both 2 KiB and 4 KiB tables.
func CheckEmitHalfARM() bool {
	if emitHalfChecked {
		return true
	}
	var storage [1028]uint32
	start := 1
	if uintptr(unsafe.Pointer(&storage[start]))&7 != 0 {
		start++
	}
	for i := range storage {
		storage[i] = uint32(i)*0x54eb2753 + 0xc23e9651
	}
	tab := storage[start : start+1024]
	tab[0], tab[1] = 0x7fff8000, 0xffff0001
	original := storage
	dst := make([]int32, 4*16384+2)
	for i := range dst {
		dst[i] = emitHalfGuard
	}
	var all [129]emitHalfTestGroup
	for t := range all {
		all[t] = emitHalfTestGroup{t, 1 + (t & 1)}
	}
	var many [255]emitHalfTestGroup
	for i := range many {
		many[i] = emitHalfTestGroup{i & 3, 1}
	}
	for _, table := range [][]uint32{tab[:512], tab} {
		if !checkEmitHalfStage(dst, table, all[:], 0, 0) ||
			!checkEmitHalfStage(dst, table, many[:], 18, 2) ||
			!checkEmitHalfStage(dst, table, []emitHalfTestGroup{{0, 256}}, 0, 0) ||
			!checkEmitHalfStage(dst, table, []emitHalfTestGroup{{1, 1}}, 2, 0) ||
			!checkEmitHalfStage(dst, table, []emitHalfTestGroup{{1, 256}, {3, 255}, {128, 2}}, 0, 2) {
			return false
		}
	}
	// These headers have no following operands or positions. They must
	// take the error exit before the first indirect jump or ID read.
	var bad uint16
	for t := 129; t <= 255; t++ {
		bad = uint16(t << 8)
		lo, hi := emitHalfARM(&dst[1], (*byte)(unsafe.Pointer(&bad)), &tab[0], 2, 1)
		if lo != 0 || hi != 0 || bad != uint16(t<<8) {
			return false
		}
	}
	for _, x := range dst {
		if x != emitHalfGuard {
			return false
		}
	}
	if storage != original {
		return false
	}
	emitHalfChecked = true
	return true
}
