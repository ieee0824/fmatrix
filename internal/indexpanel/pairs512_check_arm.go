//go:build !zeroprobe && arm.6 && armprobe && pairs512probe && arborprobe && !purego

package indexpanel

import "unsafe"

var pairs512Checked bool

// Force all 129 row widths, a 256-row repetition, both kinds of
// short positions, all specialized four-row classes and a partial
// last tile. Compute the answer from the IDs, independently of the
// layout and of the Go reader. IDs include 1, 255, 256 and 511.
func CheckPairs512ARM() bool {
	if pairs512Checked {
		return true
	}
	const m = 5*256 + 3
	table := make([]uint32, 1026)
	if uintptr(unsafe.Pointer(&table[0]))&7 != 0 {
		table = table[1:]
	}
	for i := range 512 {
		putRoundEntry(table, i, codeInput([]int8{int8(i*33 + 11), -128, int8(127 - i/2), int8(i ^ i>>8)}, 0, false))
	}
	dst := make([]int32, 4*m+2)
	want := make([]int32, 4*m)
	s := pairsRows{at: make([]int, m+1), ids: make([]uint16, 0, 24576)}
	add := func(i, t, h int) {
		v := roundEntry(table, 0)
		for k := range t {
			j := 1 + k
			if k == t-h-1 {
				j = 255
			}
			if k >= t-h {
				j = 256 + k - (t - h)
			}
			if k == t-1 && h != 0 {
				j = 511
			}
			s.ids = append(s.ids, uint16(j))
			v = roundAdd(v, roundEntry(table, j), false)
		}
		s.at[i+1] = len(s.ids)
		projectStore(want[4*i:], v)
	}
	for i := range 256 {
		n := (i * 73) % 129
		add(i, n, n/2)
	}
	for i := 256; i < 512; i++ {
		add(i, 2, 1)
	}
	i := 512
	for t := 1; t <= 4; t++ {
		for h := 0; h <= t; h++ {
			for range 16 {
				add(i, t, h)
				i++
			}
		}
	}
	for ; i < 768; i++ {
		add(i, 0, 0)
	}
	for ; i < 1024; i++ {
		add(i, 1+(i&7), i&1)
	}
	for ; i < 1280; i++ {
		add(i, 0, 0)
	}
	for ; i < m; i++ {
		add(i, i-1279, 1)
	}
	for _, mode := range [...]Pairs512Mode{PairsTriple, PairsOldTop, PairsTop, PairsJoin, PairsSave} {
		buf := s.pack(0, mode)
		if uintptr(unsafe.Pointer(&buf[0]))&3 != 0 {
			return false
		}
		for j := range dst {
			dst[j] = 0x23456789
		}
		switch mode {
		case PairsTriple:
			pairsTripleARM(&dst[1], &buf[0], &table[0], len(buf))
		case PairsOldTop, PairsTop:
			pairsTopARM(&dst[1], &buf[0], &table[0], len(buf))
		case PairsJoin:
			pairsJoinARM(&dst[1], &buf[0], &table[0], len(buf))
		case PairsSave:
			pairsSaveARM(&dst[1], &buf[0], &table[0], len(buf))
		}
		if dst[0] != 0x23456789 || dst[4*m+1] != 0x23456789 {
			return false
		}
		for j, x := range want {
			if dst[j+1] != x {
				return false
			}
		}
	}
	pairs512Checked = true
	return true
}
