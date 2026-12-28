//go:build arm.6 && armprobe && tritprobe && !purego && !zeroprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"unsafe"
)

type tritRouteTestRow struct {
	mode, width, copies int
}

// For mode 0 produce a suffix of the desired length. For either inheritance
// mode the caller has just emitted a full-width reset. Flip signs to exercise
// magnitude two. An odd signed width also deletes one old coefficient.
func tritRouteTestTarget(prev [128]int8, row tritRouteTestRow, wide bool, i int) [128]int8 {
	var a [128]int8
	if row.mode == 0 {
		for j := len(a) - row.width; j < len(a); j++ {
			a[j] = int8(1 - 2*((i+j)&1))
			if i < 2 {
				a[j] = int8(1 - 2*i)
			}
		}
		return a
	}
	for j, v := range prev {
		a[j] = int8(row.mode) * v
	}
	flips := row.width
	if !wide {
		flips /= 2
		if row.width&1 != 0 {
			a[127-flips] = 0
		}
	}
	for j := 128 - flips; j < 128; j++ {
		a[j] = -a[j]
	}
	return a
}

// Compare with an independent int32 dot product. The alternating destinations
// start at 8191 and 0. The longest copy chain visits every 13-bit position.
func checkTritRoutePacket(test []tritRouteTestRow, wide bool, skew int) bool {
	var b [128][4]int8
	var memory [1028]uint32
	first := 1
	if uintptr(unsafe.Pointer(&memory[first]))&7 != 0 {
		first++
	}
	for i := range memory {
		memory[i] = 0xe3c5124f
	}
	slots := 2
	if wide {
		slots = 4
	}
	table := memory[first : first+2*slots*len(b)]
	for j := range b {
		b[j] = [4]int8{int8(83*j + 61), int8(23*j - 107), -128, int8(255*(j&1) - 128)}
		for k := range slots {
			scale := (1 + k/2) * (1 - 2*(k&1))
			for lane := 0; lane < 2; lane++ {
				low := uint16(int(b[j][lane]) * scale)
				high := uint16(int(b[j][lane+2]) * scale)
				table[2*(slots*j+k)+lane] = uint32(low) | uint32(high)<<16
			}
		}
	}
	saved := memory
	m, terms := 0, 0
	for _, r := range test {
		m += r.copies
		terms += r.width
	}
	const limit = 8192
	if len(test) == 0 || test[0].mode != 0 || m > limit {
		return false
	}
	size := 2*(m+terms) + len(test)
	raw := bytes.Repeat([]byte{0xad}, size+12)
	at := 4 + int(-uintptr(unsafe.Pointer(&raw[0]))&3) + skew
	src := raw[at : at+size]
	dst := make([]int32, 4*limit+2)
	for j := range dst {
		dst[j] = 0x37eac851
	}
	expected := append([]int32(nil), dst...)
	lo, hi := 0, size-len(test)
	var prev [128]int8
	for i, r := range test {
		a := tritRouteTestTarget(prev, r, wide, i)
		var dot [4]int32
		start := hi
		for j, x := range a {
			for lane, y := range b[j] {
				dot[lane] += int32(x) * int32(y)
			}
			delta := int(x) - r.mode*int(prev[j])
			id := slots * j
			if delta < 0 {
				id++
				delta = -delta
			}
			if wide && delta == 2 {
				id += 2
				delta = 1
			}
			for range delta {
				hi -= 2
				binary.LittleEndian.PutUint16(src[hi:], uint16(8*id))
			}
		}
		if start-hi != 2*r.width {
			return false
		}
		src[size-1-i] = byte(128 - r.width)
		for copy := range r.copies {
			p := lo / 2
			dest := p / 2
			if p&1 == 0 {
				dest = limit - 1 - dest
			}
			copyFlag := 0
			if copy+1 < r.copies {
				copyFlag = 1 << 13
			}
			flags := 0
			if copy != 0 {
				// Duplicate positions must ignore both mode bits.
				flags = (copy % 4) << 14
			} else if r.mode == 0 {
				flags = 1 << 15
			} else if r.mode < 0 {
				flags = 1 << 14
			}
			binary.LittleEndian.PutUint16(src[lo:], uint16(dest|copyFlag|flags))
			lo += 2
			for lane, x := range dot {
				expected[1+4*dest+lane] = x
			}
		}
		prev = a
	}
	if lo != hi {
		return false
	}
	original := append([]byte(nil), raw...)
	tritRouteARM(&dst[1], &src[0], &table[0], size, len(test))
	if memory != saved || !bytes.Equal(raw, original) {
		return false
	}
	for j, x := range dst {
		if x != expected[j] {
			return false
		}
	}
	return true
}

// CheckTritRouteARM checks every skip with and without copies, both table
// widths and both signs of inheritance. It does not call a table builder.
func CheckTritRouteARM() bool {
	for _, wide := range []bool{false, true} {
		for _, skew := range []int{0, 2} {
			copies := 1 + skew
			rows := []tritRouteTestRow{{0, 128, 1}, {0, 128, 1}}
			for t := 0; t <= 128; t++ {
				rows = append(rows, tritRouteTestRow{0, t, copies})
				for _, mode := range []int{1, -1} {
					rows = append(rows, tritRouteTestRow{0, 128, 1}, tritRouteTestRow{mode, t, copies})
				}
			}
			if !checkTritRoutePacket(rows, wide, skew) ||
				!checkTritRoutePacket([]tritRouteTestRow{{0, 0, 1}}, wide, skew) ||
				!checkTritRoutePacket([]tritRouteTestRow{{0, 1, 1}, {0, 0, 1}}, wide, skew) {
				return false
			}
		}
	}
	if !checkTritRoutePacket([]tritRouteTestRow{{0, 1, 8192}}, true, 2) {
		return false
	}
	// Out-of-range skips must return before touching any table or output.
	var bad [2]uint16
	var guard [4]int32
	for skip := 129; skip <= 255; skip++ {
		bad = [2]uint16{1 << 15, uint16(skip)}
		tritRouteARM(&guard[0], (*byte)(unsafe.Pointer(&bad[0])), nil, 3, 1)
		if guard != [4]int32{} {
			return false
		}
	}
	return true
}
