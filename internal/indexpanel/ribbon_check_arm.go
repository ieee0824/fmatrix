//go:build arm.6 && armprobe && ribbonprobe && !zeroprobe && !purego

package indexpanel

import "unsafe"

var ribbonChecked bool

// Force every defined destination to execute between two ordinary rows.
// Check row counts, ID 254, signed lane boundaries and the output guards.
func CheckRibbonARM() bool {
	if ribbonChecked {
		return true
	}
	tab := make([]uint32, 514)
	if uintptr(unsafe.Pointer(&tab[0]))&7 != 0 {
		tab = tab[1:]
	}
	for j := range 255 {
		putRoundEntry(tab, j, codeInput([]int8{int8(j - 127), -128, 127, int8(127 - j)}, 0, false))
	}
	putRoundEntry(tab, 255, codeInput([]int8{1, 2, -3, 4}, 0, false))
	buf := make([]byte, 256)
	actual := make([]int32, 4*257+2)
	want := make([]int32, 4*257)
	check := func(s ribStep) bool {
		lo, hi := 0, len(buf)
		hi--
		buf[hi] = 0
		hi--
		buf[hi] = s.header()
		n, width := int(s.n), int(s.w)
		inputs := n
		if s.k == ribCopy {
			hi--
			buf[hi] = s.n
			inputs = 1
		}
		projectStore(want, roundEntry(tab, 255))
		for i := range inputs {
			acc := roundEntry(tab, 255)
			for j := range width {
				id := byte(254 - (j+7*i)%255)
				if s.k == ribAcross || j < width&^3 {
					buf[lo] = id
					lo++
				} else {
					hi--
					buf[hi] = id
				}
				acc = roundAdd(acc, roundEntry(tab, int(id)), false)
			}
			projectStore(want[4*(i+1):], acc)
		}
		for i := inputs; i < n; i++ {
			copy(want[4*(i+1):4*(i+2)], want[4:8])
		}
		hi--
		buf[hi] = 1
		hi--
		buf[hi] = 0
		projectStore(want[4*(n+1):], roundAdd(roundEntry(tab, 255), roundEntry(tab, 0), false))
		used := lo + copy(buf[lo:], buf[hi:])
		for j := range actual {
			actual[j] = 0x7654321
		}
		ribbonRowsARM(&actual[1], &buf[0], &tab[0], &tab[510], used)
		if actual[0] != 0x7654321 || actual[4*(n+2)+1] != 0x7654321 {
			return false
		}
		for i, v := range want[:4*(n+2)] {
			if actual[1+i] != v {
				return false
			}
		}
		return true
	}
	for w := range 128 {
		if !check(ribStep{n: 1, w: byte(w)}) {
			return false
		}
	}
	for w := 1; w <= 8; w++ {
		for n := 1; n <= 4; n++ {
			s := ribStep{n: byte(n), w: byte(w), k: ribLine}
			if !check(s) {
				return false
			}
			_, s.k = ribGroup(n, w, true)
			if s.k == ribAcross && !check(s) {
				return false
			}
		}
	}
	for w := range 9 {
		for _, n := range [4]byte{2, 4, 128, 255} {
			if !check(ribStep{n: n, w: byte(w), k: ribCopy}) {
				return false
			}
		}
	}
	ribbonChecked = true
	return true
}
