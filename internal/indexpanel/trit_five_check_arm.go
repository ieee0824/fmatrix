//go:build arm.6 && armprobe && fiveprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var checkedTritFive bool

// Inspect the whole final table. The short group overwrites only the
// beginning of the last bank. Its suffix must still be the preceding
// pass's full table, and no other bank may be disturbed.
func checkFiveTable(actual []uint32, b []int8, banks int) bool {
	var ref [972]uint32
	fiveTable(ref[:], b, 24)
	if banks == 2 {
		fiveTable(ref[486:], b, 23)
	}
	fiveTable(ref[486*(banks-1):], b, 25)
	for j := range 243 * banks {
		v := roundEntry(ref[:], j)
		lo := uint32(v)&65535 | uint32(v>>32)<<16
		hi := uint32(v>>16)&65535 | uint32(v>>48)<<16
		if actual[2*j] != lo || actual[2*j+1] != hi {
			return false
		}
	}
	return true
}

func checkFiveRun(align int) bool {
	const n = 247
	const poison = 0x5b492e1c
	var left [128 * n]int8
	var raw [26*n/4 + 5]uint32
	var rhs [132]uint32
	var scratch [976]uint32
	var dst [4*n + 4]int32
	var want [4 * n]int32
	off, start := 1+align, 1
	if uintptr(unsafe.Pointer(&scratch[start]))&7 != 0 {
		start++
	}
	b := (*[512]int8)(unsafe.Pointer(&rhs[off]))
	for j := range b {
		b[j] = int8(53*j + align*31 - 128)
		if align == 0 {
			if j%4 == 0 {
				b[j] = -128
			}
			if j%4 == 1 {
				b[j] = 127
			}
		}
	}
	for i := range n {
		for group := range 26 {
			v := (i + 240 + 53*group) % 243
			for k := range min(5, 128-group*5) {
				j := 5*group + k
				x := int8(v%3) - 1
				v /= 3
				if i < 3 {
					x = [3]int8{-1, 1, 0}[i]
				}
				left[128*i+j] = x
				for t := range 4 {
					want[4*i+t] += int32(x) * int32(b[4*j+t])
				}
			}
		}
	}
	oldB := rhs
	for _, small := range []bool{true, false} {
		for _, m := range [...]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 246, n} {
			p, e := PackTritFive(left[:128*m], m, 128, small)
			if e != nil {
				return false
			}
			a := (*[26 * n]byte)(unsafe.Pointer(&raw[off]))[:p.Bytes()]
			copy(a, p.data)
			p.data = a
			oldA := raw
			for j := range scratch {
				scratch[j] = poison
			}
			for j := range dst {
				dst[j] = poison
			}
			work := scratch[start : start+p.WorkLen4()]
			if !p.nativeFive(dst[off:off+4*m], b[:], work) || raw != oldA || rhs != oldB ||
				!checkFiveTable(work, b[:], p.banks) {
				return false
			}
			for j, v := range scratch {
				if (j < start || j >= start+len(work)) && v != poison {
					return false
				}
			}
			for j, v := range dst {
				x := int32(poison)
				if j >= off && j < off+4*m {
					x = want[j-off]
				}
				if x != v {
					return false
				}
			}
		}
	}
	return true
}

// CheckTritFiveARM exercises every table selector, the block boundaries
// and both word alignments. It also independently checks the final table.
func CheckTritFiveARM() bool {
	if !checkedTritFive {
		checkedTritFive = checkFiveRun(0) && checkFiveRun(1)
	}
	return checkedTritFive
}
